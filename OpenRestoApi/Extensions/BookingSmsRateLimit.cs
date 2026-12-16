using System.Net;

namespace OpenRestoApi.Extensions;

/// <summary>Limits SMS opt-ins without rejecting or throttling the reservation itself.</summary>
public sealed class BookingSmsRateLimit(IConfiguration configuration)
{
    internal static readonly object SourceKey = new();
    private readonly HashSet<IPAddress> _trustedProxies = configuration
        .GetSection("BookingSms:TrustedProxies").Get<string[]>()?
        .Select(value => IPAddress.TryParse(value, out IPAddress? address) ? Normalize(address) : null)
        .OfType<IPAddress>().ToHashSet() ?? [];
    private readonly Dictionary<IPAddress, int> _counts = [];
    private DateTime _resetAt;

    public void CaptureSource(HttpContext context)
    {
        IPAddress? peer = context.Connection.RemoteIpAddress;
        if (peer is null) return;
        IPAddress address = Normalize(peer);
        if (_trustedProxies.Contains(address))
        {
            // The configured immediate proxy must append the socket peer to X-Forwarded-For.
            string forwarded = context.Request.Headers["X-Forwarded-For"].ToString();
            string lastHop = forwarded[(forwarded.LastIndexOf(',') + 1)..].Trim();
            if (IPAddress.TryParse(lastHop, out IPAddress? client))
                address = Normalize(client);
        }
        // Clients can rotate IPv6 interface addresses within their assigned network.
        if (address.AddressFamily == System.Net.Sockets.AddressFamily.InterNetworkV6)
        {
            byte[] bytes = address.GetAddressBytes();
            Array.Clear(bytes, 8, 8);
            address = new IPAddress(bytes);
        }
        context.Items[SourceKey] = address;
    }

    private static IPAddress Normalize(IPAddress address) =>
        address.IsIPv4MappedToIPv6 ? address.MapToIPv4() : address;

    public bool TryAcquire(HttpContext context)
    {
        if (context.Items[SourceKey] is not IPAddress address) return false;
        lock (_counts)
        {
            DateTime now = DateTime.UtcNow;
            if (now >= _resetAt)
            {
                _counts.Clear();
                _resetAt = now.AddHours(1);
            }
            if (_counts.GetValueOrDefault(address) >= 5
                || (_counts.Count >= 4096 && !_counts.ContainsKey(address)))
                return false;
            _counts[address] = _counts.GetValueOrDefault(address) + 1;
            return true;
        }
    }
}
