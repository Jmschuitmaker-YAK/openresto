using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.Data.Sqlite;
using Microsoft.EntityFrameworkCore;
using OpenRestoApi.Core.Domain;
using OpenRestoApi.Infrastructure.Persistence;
using OpenRestoApi.Infrastructure.Printing;
namespace OpenRestoApi.Tests.Migrations;

public sealed class TakeawayPrintTests:IDisposable
{
 readonly SqliteConnection c=new("Data Source=:memory:");readonly AppDbContext db;readonly PrintQueueStore store;readonly int restaurant;readonly string token;
 public TakeawayPrintTests(){c.Open();db=new(new DbContextOptionsBuilder<AppDbContext>().UseSqlite(c).Options);db.Database.Migrate();db.Restaurants.Add(new Restaurant{Name="Eilanderij fixture",Timezone="Europe/Amsterdam"});db.SaveChanges();restaurant=db.Restaurants.Single().Id;store=new(c);token=store.Register(restaurant,"bar","nl")!.Token;}
 internal static TakeawayDocument Fixture()=>new(1,"eilanderij-private",901,"179000001",63,DateTimeOffset.UtcNow.AddMinutes(-2).ToString("O"),DateTimeOffset.UtcNow.AddHours(2).ToString("O"),DateTimeOffset.UtcNow.ToString("O"),new("ASTRA TEST Voorbeeld","owner@example.invalid","0600000000"),[new("Wisseltaart",2,425,[new("Stroopwafel",-250),new("Slagroom",90)],"Apart verpakken"),new("Pizza",1,1000,[],"Zonder ui")],1530);
 void Sql(string sql){using var q=c.CreateCommand();q.CommandText=sql;q.ExecuteNonQuery();}
 long Count(string table){using var q=c.CreateCommand();q.CommandText="SELECT COUNT(*) FROM "+table;return (long)q.ExecuteScalar()!;}
 [Fact]
 public void BuzzerEligibilityIsFrozenOnFirstPublication()
 {
  var legacy=Fixture();
  var publicOrder=legacy with {OrderId=902};
  store.EnqueueTakeaway(restaurant,legacy.Source,legacy);
  Assert.False(store.EnqueueTakeaway(restaurant,legacy.Source,legacy,true).Created);
  store.EnqueueTakeaway(restaurant,publicOrder.Source,publicOrder,true);
  Assert.False(store.EnqueueTakeaway(restaurant,publicOrder.Source,publicOrder).Created);
  var first=store.ClaimNext(token).Job!;
  Assert.False(first.OnlineTakeawayBuzzer);
  store.Complete(token,first.Id,first.Lease,"sent",null);
  var second=store.ClaimNext(token).Job!;
  Assert.True(second.OnlineTakeawayBuzzer);
  store.Complete(token,second.Id,second.Lease,"sent",null);
  Assert.False(store.QueueReprint(restaurant,second.Id));
  Assert.Null(store.ClaimNext(token).Job);
 }
 [Fact]
 public void OnlyNewOriginalReservationTicketCanBuzz()
 {
  store.SetEnabled(restaurant,true);
  Assert.True(store.QueueTest(restaurant));
  var test=store.ClaimNext(token).Job!;
  Assert.False(test.ReservationBuzzer);
  store.Complete(token,test.Id,test.Lease,"sent",null);

  var booking=new Booking{RestaurantId=restaurant,BookingRef="buzzer-fixture",CustomerName="Fixture",Seats=2,Date=DateTime.UtcNow.AddHours(2)};
  db.Bookings.Add(booking);
  db.SaveChanges();
  var original=store.ClaimNext(token).Job!;
  Assert.True(original.ReservationBuzzer);
  Assert.False(original.OnlineTakeawayBuzzer);
  Assert.Null(original.ExpiresAt);
  store.Complete(token,original.Id,original.Lease,"sent",null);
  Assert.True(store.QueueReprint(restaurant,original.Id));
  var reprint=store.ClaimNext(token).Job!;
  Assert.Contains("HERDRUK",reprint.Text);
  Assert.False(reprint.ReservationBuzzer);
  store.Complete(token,reprint.Id,reprint.Lease,"sent",null);

  booking.Seats=3;
  db.SaveChanges();
  var changed=store.ClaimNext(token).Job!;
  Assert.False(changed.ReservationBuzzer);
  store.Complete(token,changed.Id,changed.Lease,"sent",null);

  booking.IsCancelled=true;
  db.SaveChanges();
  var cancelled=store.ClaimNext(token).Job!;
  Assert.False(cancelled.ReservationBuzzer);
  store.Complete(token,cancelled.Id,cancelled.Lease,"sent",null);

  booking.IsCancelled=false;
  db.SaveChanges();
  var reopened=store.ClaimNext(token).Job!;
  Assert.False(reopened.ReservationBuzzer);
 }
 [Fact]public void FullDocument_Replay_Retention_Conflict_NoBooking()
 {
  var d=Fixture();var first=store.EnqueueTakeaway(restaurant,d.Source,d);Assert.True(first.Created);Assert.Equal(first.Job,store.EnqueueTakeaway(restaurant,d.Source,d).Job);Assert.Equal(0,Count("Bookings"));
  var claim=store.ClaimNext(token).Job!;Assert.StartsWith("AFHALEN 63 | WEB #901\n",claim.Text);foreach(string s in new[]{d.Customer.Name,d.Customer.Email,d.Customer.Phone,"Stroopwafel","Slagroom","Apart verpakken","Zonder ui","EUR 15,30"})Assert.Contains(s,claim.Text);
  Assert.NotNull(claim.ExpiresAt);Assert.Equal(PrintQueueStore.ResultCode.Accepted,store.Complete(token,claim.Id,claim.Lease,"sent",null));
  Sql("UPDATE PrintJobs SET CompletedAt=1");store.Prune();var replay=store.EnqueueTakeaway(restaurant,d.Source,d);Assert.False(replay.Created);Assert.Equal(first.Job.Id,replay.Job.Id);Assert.Equal("sent",replay.Job.Status);Assert.Null(store.ClaimNext(token).Job);Assert.False(store.QueueReprint(restaurant,claim.Id));
  using(var q=c.CreateCommand()){q.CommandText="SELECT PrintText FROM PrintJobs";Assert.Equal(DBNull.Value,q.ExecuteScalar());}
  Assert.Throws<InvalidOperationException>(()=>store.EnqueueTakeaway(restaurant,d.Source,d with {Customer=d.Customer with {Name="Different"}}));
  Assert.Throws<InvalidOperationException>(()=>store.EnqueueTakeaway(restaurant,d.Source,d with {NativeReceiptId="179000002"}));Assert.Equal(1,Count("PrintJobs"));
 }
 [Theory][InlineData(true)][InlineData(false)]public void Expiry_BothPruneAndClaim_RedactsAndNeverOffers(bool prune)
 {
  var d=Fixture();var j=store.EnqueueTakeaway(restaurant,d.Source,d);Sql("UPDATE PrintJobs SET ExpiresAt=1");if(prune)store.Prune();Assert.Null(store.ClaimNext(token).Job);var s=store.GetTakeaway(restaurant,d.Source,j.Job.Id)!;Assert.Equal("uncertain",s.Status);Assert.Equal("expired",s.Reason);
  using var q=c.CreateCommand();q.CommandText="SELECT PrintText FROM PrintJobs";Assert.Equal(DBNull.Value,q.ExecuteScalar());Assert.Equal(j.Job.Id,store.EnqueueTakeaway(restaurant,d.Source,d).Job.Id);
 }
 [Fact]public void InvalidDocument_ProducesNoJobs()
 {
  var d=Fixture();foreach(var bad in new[]{d with {Table=0},d with {Table=85},d with {TotalCents=1},d with {NativeReceiptId=""},d with {Customer=d.Customer with {Email=""}},d with {Customer=d.Customer with {Name="A\u001b@cut"}},d with {Customer=d.Customer with {Name="不可"}},d with {Items=[]},d with {VerifiedAt=DateTimeOffset.UtcNow.AddHours(-1).ToString("O")}})Assert.Throws<ArgumentException>(()=>store.EnqueueTakeaway(restaurant,d.Source,bad));
  Assert.Throws<UnauthorizedAccessException>(()=>store.EnqueueTakeaway(restaurant,"other-source",d));Assert.Equal(0,Count("PrintJobs"));
 }
 [Fact]public void ExistingReservationPairingTestReprintAndTakeawayShareFifo()
 {
  store.SetEnabled(restaurant,true);db.Bookings.Add(new Booking{RestaurantId=restaurant,BookingRef="reserve-fixture",CustomerName="Reserve fixture",Seats=2,Date=DateTime.UtcNow.AddHours(2)});db.SaveChanges();var d=Fixture();store.EnqueueTakeaway(restaurant,d.Source,d);var a=store.ClaimNext(token).Job!;Assert.Contains("RESERVERING",a.Text);Assert.Null(a.ExpiresAt);Assert.Null(store.ClaimNext(token).Job);store.Complete(token,a.Id,a.Lease,"sent",null);Assert.True(store.QueueReprint(restaurant,a.Id));var b=store.ClaimNext(token).Job!;Assert.Contains("AFHALEN",b.Text);store.Complete(token,b.Id,b.Lease,"sent",null);Assert.Contains("HERDRUK",store.ClaimNext(token).Job!.Text);Assert.NotNull(store.GetAgent(restaurant));
 }
 [Fact]public async Task ConcurrentLostAcknowledgementOffersHaveOneIdentity()
 {
  string path=Path.Combine(Path.GetTempPath(),Guid.NewGuid()+".sqlite");
  try
  {
   int id;using(var connection=new SqliteConnection("Data Source="+path)){connection.Open();using var context=new AppDbContext(new DbContextOptionsBuilder<AppDbContext>().UseSqlite(connection).Options);context.Database.Migrate();var r=new Restaurant{Name="Concurrent fixture",Timezone="Europe/Amsterdam"};context.Restaurants.Add(r);context.SaveChanges();id=r.Id;new PrintQueueStore(connection).Register(id,"bar","nl");}
   var d=Fixture();var tasks=Enumerable.Range(0,8).Select(_=>Task.Run(()=>{using var connection=new SqliteConnection("Data Source="+path);connection.Open();return new PrintQueueStore(connection).EnqueueTakeaway(id,d.Source,d);}));
   var offers=await Task.WhenAll(tasks);Assert.Single(offers.Select(o=>o.Job.Id).Distinct());Assert.Equal(1,offers.Count(o=>o.Created));
  }
  finally{SqliteConnection.ClearAllPools();File.Delete(path);}
 }
 [Fact]public void UpgradePreservesOldJobsAgentAndTriggers()
 {
  using var connection=new SqliteConnection("Data Source=:memory:");connection.Open();using var context=new AppDbContext(new DbContextOptionsBuilder<AppDbContext>().UseSqlite(connection).Options);
  context.GetService<Microsoft.EntityFrameworkCore.Migrations.IMigrator>().Migrate("20261124180000_AddPrintOutbox");
  context.Restaurants.Add(new Restaurant{Name="Upgrade fixture",Timezone="Europe/Amsterdam"});context.SaveChanges();int rid=context.Restaurants.Single().Id;
  using(var q=connection.CreateCommand()){q.CommandText="INSERT INTO PrintAgents(Id,RestaurantId,TokenHash,Printer,Locale) VALUES('old-agent',$r,'old-hash','bar','nl');INSERT INTO PrintJobs(Id,AgentId,RestaurantId,Kind,BookingRef,CustomerName,Seats,Timezone,RestaurantName,Printer,Locale,CreatedAt,AvailableAt) VALUES('old-job','old-agent',$r,'test','','',0,'Europe/Amsterdam','Old fixture','bar','nl',unixepoch(),unixepoch());";q.Parameters.AddWithValue("$r",rid);q.ExecuteNonQuery();}
  context.Database.Migrate();var upgraded=new PrintQueueStore(connection);Assert.Equal("old-agent",upgraded.GetAgent(rid)!.AgentId);var job=Assert.Single(upgraded.GetJobs(rid));Assert.Equal("old-job",job.Id);Assert.Equal("reservation",job.DocumentType);Assert.True(upgraded.QueueTest(rid));
  using var cmd=connection.CreateCommand();cmd.CommandText="SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('PrintBookingCreated','PrintBookingUpdated')";Assert.Equal(2L,cmd.ExecuteScalar());cmd.CommandText="SELECT ReservationBuzzer FROM PrintJobs WHERE Id='old-job'";Assert.Equal(0L,cmd.ExecuteScalar());
 }
 [Fact]public void SharedContractFixtureRendersAndOversizeCannotQueue()
 {
  string path=Path.GetFullPath(Path.Combine(AppContext.BaseDirectory,"../../../../contracts/takeaway-print-v1.fixture.json"));
  var d=System.Text.Json.JsonSerializer.Deserialize<TakeawayDocument>(File.ReadAllText(path),new System.Text.Json.JsonSerializerOptions(System.Text.Json.JsonSerializerDefaults.Web))!;
  string expected=File.ReadAllText(Path.Combine(Path.GetDirectoryName(path)!,"takeaway-bar-receipt.fixture.txt")).Replace("\r\n","\n");
  var sample=d with {Customer=d.Customer with {Name="Jan de Vries",Email="jan@example.invalid"}};
  Assert.Equal(expected,TakeawayFormat.Render(sample,"De Eilanderij","Europe/Amsterdam"));
  var huge=Fixture() with {Items=Enumerable.Range(0,40).Select(_=>new TakeawayItem(new string('A',200),1,1,Enumerable.Range(0,40).Select(_=>new TakeawayModifier(new string('B',100),0)).ToList(),new string('C',200))).ToList(),TotalCents=40};
  Assert.Throws<ArgumentException>(()=>store.EnqueueTakeaway(restaurant,huge.Source,huge));Assert.Equal(0,Count("PrintJobs"));
 }
 [Fact]public void LateVerificationCannotResurrectOldCollection()
 {
  var d=Fixture() with {Pickup=DateTimeOffset.UtcNow.AddHours(-2).ToString("O")};Assert.Throws<ArgumentException>(()=>store.EnqueueTakeaway(restaurant,d.Source,d));Assert.Equal(0,Count("PrintJobs"));
 }
 public void Dispose(){db.Dispose();c.Dispose();}
}
