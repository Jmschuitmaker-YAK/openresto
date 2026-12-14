using Microsoft.EntityFrameworkCore;
using System.Globalization;
using Microsoft.AspNetCore.Authorization;
using Microsoft.AspNetCore.Mvc;
using Microsoft.AspNetCore.RateLimiting;
using Microsoft.Data.Sqlite;
using OpenRestoApi.Core.Application.Utilities;
using OpenRestoApi.Infrastructure.Auth;
using OpenRestoApi.Infrastructure.Persistence;
using OpenRestoApi.Infrastructure.Printing;
namespace OpenRestoApi.Controllers;

// Disabled unless an owner explicitly binds an existing scoped producer key to
// this source and restaurant. Does not pair/rotate an agent or touch bookings.
[ApiController]
[Authorize(Policy=AuthPolicies.RequireOwner)]
[RequiresScope(ApiKeyScopes.TakeawayPrint,ApiKeyScopes.Write)]
[EnableRateLimiting("public")]
[ApiExplorerSettings(IgnoreApi=true)]
[Route("api/takeaway-print/v1/jobs")]
[RequestSizeLimit(65536)]
public sealed class TakeawayPrintController(AppDbContext db,IConfiguration configuration):ControllerBase
{
    private (int Restaurant,string Source)? Binding()
    {
        IConfigurationSection c=configuration.GetSection("TakeawayPrinting");
        if(!c.GetValue<bool>("Enabled"))return null;
        int restaurant=c.GetValue<int>("RestaurantId"),key=c.GetValue<int>("ProducerKeyId");
        string? source=c["SourceId"];
        if(restaurant<=0||key<=0||string.IsNullOrEmpty(source))return null;
        if(!User.IsApiKeyAuthenticated()||User.FindFirst(ApiKeyClaimTypes.KeyId)?.Value!=key.ToString(CultureInfo.InvariantCulture))return null;
        return (restaurant,source);
    }
    private PrintQueueStore Store(){db.Database.OpenConnection();return new((SqliteConnection)db.Database.GetDbConnection());}
    [HttpPost]
    public IActionResult Publish(TakeawayDocument document)
    {
        Response.Headers.CacheControl="no-store";
        var binding=Binding();if(binding is null)return StatusCode(403);
        try
        {
            bool buzzer = Request.Headers.TryGetValue("X-Online-Takeaway-Buzzer", out var buzzerHeader)
                && buzzerHeader.Count == 1 && buzzerHeader[0] == "1";
            TakeawayPublication p=Store().EnqueueTakeaway(binding.Value.Restaurant,binding.Value.Source,document,buzzer);
            return p.Created?StatusCode(201,p.Job):Ok(p.Job);
        }
        catch(UnauthorizedAccessException){return StatusCode(403);}
        catch(ArgumentException){return BadRequest(new {code="INVALID_OR_EXPIRED_PRINT_DOCUMENT"});}
        catch(InvalidOperationException){return Conflict(new {code="PRINT_CONFLICT_OR_AGENT_UNAVAILABLE"});}
        catch(SqliteException){return StatusCode(503,new {code="PRINT_STORE_UNAVAILABLE"});}
    }
    [HttpGet("{id}")]
    public IActionResult Status(string id)
    {
        Response.Headers.CacheControl="no-store";
        var binding=Binding();if(binding is null)return StatusCode(403);
        var job=Store().GetTakeaway(binding.Value.Restaurant,binding.Value.Source,id);
        return job is null?NotFound():Ok(job);
    }
}
