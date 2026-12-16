using System.Text.Json;
using OpenRestoApi.Core.Application.Services;
using OpenRestoApi.Core.Domain;

namespace OpenRestoApi.Core.Application.Utilities;

public static class SmsGuestPhonePolicy
{
    // Public capability only: never expose the plugin configuration or credentials.
    public static bool ShouldCollect(Plugin plugin, int restaurantId)
    {
        if (!plugin.Enabled || plugin.Transport != PluginTransport.Pull
            || plugin.ManifestId != BuiltInPluginCatalog.SmsGateId
            || (plugin.RestaurantId.HasValue && plugin.RestaurantId != restaurantId)
            || plugin.ApiKey is null || plugin.ApiKey.RevokedAt.HasValue
            || plugin.ApiKey.ExpiresAt <= DateTime.UtcNow
            || !PluginEventPayloadBuilder.PluginCanReadGuests(plugin))
            return false;

        Dictionary<string, JsonElement>? config = PluginEventPayloadBuilder.ParseConfig(plugin.ConfigJson);
        return config is not null
            && config.TryGetValue("collectGuestPhone", out JsonElement value)
            && value.ValueKind == JsonValueKind.True;
    }
}
