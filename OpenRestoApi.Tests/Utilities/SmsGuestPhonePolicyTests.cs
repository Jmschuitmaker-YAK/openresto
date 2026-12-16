using OpenRestoApi.Core.Application.Utilities;
using OpenRestoApi.Core.Domain;

namespace OpenRestoApi.Tests.Utilities;

public class SmsGuestPhonePolicyTests
{
    [Theory]
    [InlineData(true, 1, true, true, true)]
    [InlineData(true, null, true, true, true)]
    [InlineData(true, 2, true, true, false)]
    [InlineData(false, 1, true, true, false)]
    [InlineData(true, 1, false, true, false)]
    [InlineData(true, 1, true, false, false)]
    public void RequiresEnabledScopedOptInAndGuestAccess(bool enabled, int? location, bool optIn, bool guests, bool expected)
    {
        var plugin = new Plugin
        {
            Enabled = enabled,
            ManifestId = BuiltInPluginCatalog.SmsGateId,
            RestaurantId = location,
            ConfigJson = optIn ? """{"collectGuestPhone":true}""" : """{"collectGuestPhone":false}""",
            ApiKey = new AdminApiKey { ScopesJson = guests ? """[{"resource":"guests","access":"read"}]""" : "[]" },
        };
        Assert.Equal(expected, SmsGuestPhonePolicy.ShouldCollect(plugin, 1));
    }
}
