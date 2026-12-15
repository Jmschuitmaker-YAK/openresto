using Microsoft.EntityFrameworkCore;
using System.Net;
using System.Net.Http.Json;
using System.Text.Json;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using OpenRestoApi.Core.Application.Utilities;
using OpenRestoApi.Core.Domain;
using OpenRestoApi.Infrastructure.Persistence;
using OpenRestoApi.Infrastructure.Printing;
using OpenRestoApi.Tests.Migrations;
namespace OpenRestoApi.Tests.Integration;
public sealed class TakeawayPrintApiTests(TestWebAppFactory factory):IClassFixture<TestWebAppFactory>
{
 [Fact]public async Task OnlyBoundProducerKeyWithScopeCanOfferCompleteDocument()
 {
  using var owner=factory.CreateAuthenticatedClient();using var anon=factory.CreateClient();int restaurant;string agentToken;
  using(var scope=factory.Services.CreateScope()){var db=scope.ServiceProvider.GetRequiredService<AppDbContext>();var r=new Restaurant{Name="Takeaway fixture",Timezone="Europe/Amsterdam"};db.Restaurants.Add(r);db.SaveChanges();restaurant=r.Id;db.Database.OpenConnection();agentToken=new PrintQueueStore((Microsoft.Data.Sqlite.SqliteConnection)db.Database.GetDbConnection()).Register(restaurant,"bar","nl")!.Token;}
  async Task<(HttpClient Client,int Id)> Key(string resource,string access){var response=await owner.PostAsJsonAsync("/api/admin/api-keys",new{name="Takeaway test",scopes=new[]{new{resource,access}}});response.EnsureSuccessStatusCode();var j=await response.Content.ReadFromJsonAsync<JsonElement>();string secret=j.GetProperty("secret").GetString()!;Assert.True(ApiKeyCrypto.TryParseId(secret,out int id));var client=factory.CreateClient();client.DefaultRequestHeaders.Add("X-API-Key",secret);return(client,id);}
  var good=await Key("takeaway-print","write");var wrong=await Key("bookings","read");var other=await Key("takeaway-print","write");var config=factory.Services.GetRequiredService<IConfiguration>();config["TakeawayPrinting:Enabled"]="true";config["TakeawayPrinting:RestaurantId"]=restaurant.ToString();config["TakeawayPrinting:SourceId"]="eilanderij-private";config["TakeawayPrinting:ProducerKeyId"]=good.Id.ToString();var doc=TakeawayPrintTests.Fixture();const string path="/api/takeaway-print/v1/jobs";
  Assert.Equal(HttpStatusCode.Unauthorized,(await anon.PostAsJsonAsync(path,doc)).StatusCode);Assert.Equal(HttpStatusCode.Forbidden,(await owner.PostAsJsonAsync(path,doc)).StatusCode);Assert.Equal(HttpStatusCode.Forbidden,(await wrong.Client.PostAsJsonAsync(path,doc)).StatusCode);Assert.Equal(HttpStatusCode.Forbidden,(await other.Client.PostAsJsonAsync(path,doc)).StatusCode);
  Assert.Equal(HttpStatusCode.Forbidden,(await good.Client.PostAsJsonAsync(path,doc with {Source="other"})).StatusCode);Assert.Equal(HttpStatusCode.BadRequest,(await good.Client.PostAsJsonAsync(path,doc with {Table=0})).StatusCode);
  good.Client.DefaultRequestHeaders.Add("X-Online-Takeaway-Buzzer","1");
  other.Client.DefaultRequestHeaders.Add("X-Online-Takeaway-Buzzer","1");
  Assert.Equal(HttpStatusCode.Forbidden,(await other.Client.PostAsJsonAsync(path,doc)).StatusCode);
  var first=await good.Client.PostAsJsonAsync(path,doc);Assert.Equal(HttpStatusCode.Created,first.StatusCode);var a=await first.Content.ReadFromJsonAsync<TakeawayJob>();var retry=await good.Client.PostAsJsonAsync(path,doc);Assert.Equal(HttpStatusCode.OK,retry.StatusCode);Assert.Equal(a,await retry.Content.ReadFromJsonAsync<TakeawayJob>());Assert.Equal(HttpStatusCode.Conflict,(await good.Client.PostAsJsonAsync(path,doc with {TotalCents=999,Items=[new("Changed",1,999,[],"")]})).StatusCode);
  using var agent=factory.CreateClient();
  agent.DefaultRequestHeaders.Authorization=new("Bearer",agentToken);
  using var claim=await agent.PostAsJsonAsync("/api/print-agent/v1/claim",new {});
  claim.EnsureSuccessStatusCode();
  var job=await claim.Content.ReadFromJsonAsync<PrintQueueStore.Claim>();
  Assert.Equal(a!.Id,job!.Id);
  Assert.True(job.OnlineTakeawayBuzzer);

 }
}
