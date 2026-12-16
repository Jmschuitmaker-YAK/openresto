using System.Net;
using Microsoft.AspNetCore.Http;
using Microsoft.Extensions.Configuration;
using OpenRestoApi.Extensions;

namespace OpenRestoApi.Tests.Services;

public sealed class BookingSmsRateLimitTests
{
    [Theory]
    [InlineData(false, false)]
    [InlineData(true, true)]
    public void ForwardedAddressOnlyChangesBudgetAtTrustedProxy(bool trustPeer, bool secondClientAllowed)
    {
        IConfiguration configuration = new ConfigurationBuilder().AddInMemoryCollection(
            trustPeer ? new Dictionary<string, string?> { ["BookingSms:TrustedProxies:0"] = "192.0.2.1" } : []).Build();
        var limiter = new BookingSmsRateLimit(configuration);

        bool TryBookSms(string client)
        {
            var context = new DefaultHttpContext();
            context.Connection.RemoteIpAddress = IPAddress.Parse("192.0.2.1");
            context.Request.Headers["X-Forwarded-For"] = $"203.0.113.12, {client}";
            limiter.CaptureSource(context);
            return limiter.TryAcquire(context);
        }

        for (int i = 0; i < 5; i++)
            Assert.True(TryBookSms("198.51.100.1"));
        Assert.False(TryBookSms("198.51.100.1"));
        Assert.Equal(secondClientAllowed, TryBookSms("198.51.100.2"));
    }
}
