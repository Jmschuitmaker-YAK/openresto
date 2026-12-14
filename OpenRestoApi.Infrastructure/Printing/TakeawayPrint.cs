using System.Globalization;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Text.RegularExpressions;
using Microsoft.Data.Sqlite;

namespace OpenRestoApi.Infrastructure.Printing;

[JsonUnmappedMemberHandling(JsonUnmappedMemberHandling.Disallow)]
public sealed record TakeawayModifier(string Name, int PriceCents);
[JsonUnmappedMemberHandling(JsonUnmappedMemberHandling.Disallow)]
public sealed record TakeawayItem(string Name, int Quantity, int BaseCents, List<TakeawayModifier> Modifiers, string Note);
[JsonUnmappedMemberHandling(JsonUnmappedMemberHandling.Disallow)]
public sealed record TakeawayContact(string Name, string Email, string Phone);
[JsonUnmappedMemberHandling(JsonUnmappedMemberHandling.Disallow)]
public sealed record TakeawayDocument(int Schema, string Source, long OrderId, string NativeReceiptId, int Table,
    string CreatedAt, string Pickup, string VerifiedAt, TakeawayContact Customer, List<TakeawayItem> Items, int TotalCents);
public sealed record TakeawayJob(string Id, string Status, string? Reason, long ExpiresAt);
public sealed record TakeawayPublication(bool Created, TakeawayJob Job);

public static class TakeawayFormat
{
    // Mirrors the existing agent's ASCII/transliteration boundary. Reject unsupported
    // text rather than silently losing a customer name or a preparation option.
    private const string Accents = "ÀÁÂÃÄÅàáâãäåÈÉÊËèéêëÌÍÎÏìíîïÒÓÔÕÖòóôõöÙÚÛÜùúûüÇçÑñ";
    public static bool Text(string? s, int max, bool empty = false) => s is not null && s.Length <= max &&
        (empty || !string.IsNullOrWhiteSpace(s)) && s.All(c => c is >= ' ' and <= '~' || Accents.Contains(c));
    public static DateTimeOffset Date(string s)
    {
        if (s is null || !Regex.IsMatch(s, @"(Z|[+-]\d{2}:\d{2})$") ||
            !DateTimeOffset.TryParse(s, CultureInfo.InvariantCulture, DateTimeStyles.None, out DateTimeOffset d))
            throw new ArgumentException("INVALID_PRINT_DOCUMENT");
        return d;
    }
    public static void Validate(TakeawayDocument d)
    {
        if (d.Schema != 1 || !Text(d.Source,64) || !Regex.IsMatch(d.Source,@"^[a-z][a-z0-9_-]*$") || d.OrderId <= 0 ||
            d.NativeReceiptId is null || !Regex.IsMatch(d.NativeReceiptId,@"^[1-9][0-9]{0,29}$") || d.Table < 60 || d.Table > 84 ||
            d.Customer is null || !Text(d.Customer.Name,100) || !Text(d.Customer.Email,254) ||
            !Regex.IsMatch(d.Customer.Email,@"^[^\s@]+@[^\s@]+\.[^\s@]+$") || !Text(d.Customer.Phone,30) ||
            !Regex.IsMatch(d.Customer.Phone,@"^[+0-9 ()-]{7,30}$") || d.Customer.Phone.Count(char.IsAsciiDigit) is < 7 or > 15 || d.Items is null || d.Items.Count is < 1 or > 40)
            throw new ArgumentException("INVALID_PRINT_DOCUMENT");
        Date(d.CreatedAt); Date(d.Pickup); Date(d.VerifiedAt);
        long sum=0;
        foreach (TakeawayItem i in d.Items)
        {
            if (i is null || !Text(i.Name,200) || i.Quantity is < 1 or > 20 || i.BaseCents is < 0 or > 10000000 ||
                !Text(i.Note,200,true) || i.Modifiers is null || i.Modifiers.Count > 40 ||
                i.Modifiers.Any(m => m is null || !Text(m.Name,100) || m.PriceCents is < -10000000 or > 10000000))
                throw new ArgumentException("INVALID_PRINT_DOCUMENT");
            sum += i.Quantity * Math.Max(0L,i.BaseCents+i.Modifiers.Sum(m=>(long)m.PriceCents));
        }
        if (d.TotalCents <= 0 || d.TotalCents > 10000000 || sum != d.TotalCents)
            throw new ArgumentException("INVALID_PRINT_DOCUMENT");
    }
    public static string Render(TakeawayDocument d,string restaurant,string timezone)
    {
        Validate(d);
        string Money(long n)=>"EUR "+(n/100m).ToString("0.00",CultureInfo.InvariantCulture).Replace('.',',');
        string Local(string s)=>TimeZoneInfo.ConvertTime(Date(s),TimeZoneInfo.FindSystemTimeZoneById(timezone)).ToString("dd-MM-yyyy HH:mm",CultureInfo.InvariantCulture);
        var s=new StringBuilder();
        s.AppendLine("AFHALEN").AppendLine(restaurant).AppendLine(Local(d.Pickup)).AppendLine($"Tafel {d.Table} | WEB #{d.OrderId}")
            .AppendLine("Besteld: "+Local(d.CreatedAt)).AppendLine("Naam: "+d.Customer.Name)
            .AppendLine("E-mail: "+d.Customer.Email).AppendLine("Telefoon: "+d.Customer.Phone).AppendLine(new string('-',42));
        foreach(TakeawayItem i in d.Items)
        {
            long unit=Math.Max(0L,i.BaseCents+i.Modifiers.Sum(m=>(long)m.PriceCents));
            s.AppendLine($"[ ] {i.Quantity} x {i.Name}  {Money(unit*i.Quantity)}");
            foreach(TakeawayModifier m in i.Modifiers) s.AppendLine($"    {m.Name} ({(m.PriceCents>=0?"+":"-")}{Money(Math.Abs((long)m.PriceCents))})");
            if(i.Note.Length>0)s.AppendLine("    Opmerking: "+i.Note);
        }
        s.AppendLine(new string('-',42)).AppendLine("TOTAAL: "+Money(d.TotalCents)).AppendLine("ONBETAALD - betalen bij afhalen")
            .AppendLine("Eventuele inwonerskorting bij afrekenen.").AppendLine("[ ] Alles ingepakt");
        string text=s.ToString().Replace("\r\n","\n");
        if(Encoding.UTF8.GetByteCount(text)>16384)throw new ArgumentException("PRINT_DOCUMENT_TOO_LARGE");
        return text;
    }
}

public sealed partial class PrintQueueStore
{
    public TakeawayPublication EnqueueTakeaway(int restaurantId,string source,TakeawayDocument d,bool onlineTakeawayBuzzer=false)
    {
        TakeawayFormat.Validate(d);
        if(d.Source!=source)throw new UnauthorizedAccessException("PRINT_SOURCE_DENIED");
        string key=$"takeaway:v1:{restaurantId}:{source}:{d.OrderId}";
        string id=Hash(key)[..32].ToLowerInvariant();
        string hash=Convert.ToHexString(SHA256.HashData(JsonSerializer.SerializeToUtf8Bytes(d)));
        using SqliteTransaction tx=connection.BeginTransaction(deferred:false);
        using(var existing=Command(tx,"SELECT Id,PayloadHash,Status,Reason,ExpiresAt FROM PrintJobs WHERE DocumentType='takeaway' AND SourceKey=$key",("$key",key)))
        using(var r=existing.ExecuteReader())
        {
            if(r.Read())
            {
                if(r.GetString(1)!=hash)throw new InvalidOperationException("PRINT_IDENTITY_PAYLOAD_CONFLICT");
                var replay=new TakeawayJob(r.GetString(0),r.GetString(2),r.IsDBNull(3)?null:r.GetString(3),r.GetInt64(4));
                r.Close();tx.Commit();return new(false,replay);
            }
        }
        // A technical delivery window, not a collection-opening rule. Old native
        // handoffs cannot be presented with a new timestamp to resurrect a job.
        long verified=TakeawayFormat.Date(d.VerifiedAt).ToUnixTimeSeconds(),expires=Math.Min(verified+15*60,TakeawayFormat.Date(d.Pickup).ToUnixTimeSeconds()+15*60);
        if(verified>Now+120||expires<=Now)throw new ArgumentException("PRINT_HANDOFF_EXPIRED");
        string? agent=null,restaurant=null,zone=null,printer=null;
        using(var q=Command(tx,"SELECT a.Id,a.Printer,r.Name,r.Timezone FROM PrintAgents a JOIN Restaurants r ON r.Id=a.RestaurantId WHERE a.RestaurantId=$id AND a.Active=1 AND a.Printer='bar' AND r.IsArchived=0",("$id",restaurantId)))
        using(var r=q.ExecuteReader())if(r.Read()){agent=r.GetString(0);printer=r.GetString(1);restaurant=r.GetString(2);zone=r.GetString(3);}
        if(agent is null)throw new InvalidOperationException("PRINT_AGENT_UNAVAILABLE");
        string text=TakeawayFormat.Render(d,restaurant!,zone!);
        using(var q=Command(tx,"""
            INSERT INTO PrintJobs(Id,AgentId,RestaurantId,Kind,BookingRef,CustomerName,Seats,Timezone,RestaurantName,Printer,Locale,CreatedAt,AvailableAt,DocumentType,SourceKey,PayloadHash,PrintText,ExpiresAt,OnlineTakeawayBuzzer)
            VALUES($id,$agent,$restaurant,'created',$ref,'',0,$zone,'',$printer,'nl',$now,$now,'takeaway',$key,$hash,$text,$expires,$buzzer)
            """,("$id",id),("$agent",agent),("$restaurant",restaurantId),("$ref","WEB #"+d.OrderId),("$zone",zone),("$printer",printer),("$now",Now),("$key",key),("$hash",hash),("$text",text),("$expires",expires),("$buzzer",onlineTakeawayBuzzer ? 1 : 0)))q.ExecuteNonQuery();
        tx.Commit();return new(true,new(id,"queued",null,expires));
    }
    public TakeawayJob? GetTakeaway(int restaurantId,string source,string id)
    {
        using SqliteTransaction tx=connection.BeginTransaction();
        using var q=Command(tx,"SELECT Id,Status,Reason,ExpiresAt FROM PrintJobs WHERE Id=$id AND RestaurantId=$restaurant AND DocumentType='takeaway' AND substr(SourceKey,1,length($source))=$source",("$id",id),("$restaurant",restaurantId),("$source",$"takeaway:v1:{restaurantId}:{source}:"));
        using var r=q.ExecuteReader();return r.Read()?new(r.GetString(0),r.GetString(1),r.IsDBNull(2)?null:r.GetString(2),r.GetInt64(3)):null;
    }
}
