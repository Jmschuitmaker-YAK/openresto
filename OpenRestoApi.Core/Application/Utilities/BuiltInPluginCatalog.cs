using System.Text.Json;
using OpenRestoApi.Core.Application.DTOs;

namespace OpenRestoApi.Core.Application.Utilities;

/// <summary>
/// Out-of-the-box official plugins shipped with OpenResto. Every entry uses the exact same
/// <see cref="PluginManifestDto"/> format as externally imported community plugins so core
/// remains hardware- and integration-agnostic.
/// </summary>
public static class BuiltInPluginCatalog
{
    public const string ReceiptPrinterId = "receipt-printer";
    public const string SmsGateId = "smsgate";

    private static readonly IReadOnlyList<(string Category, PluginManifestDto Manifest)> Entries =
    [
        (
            "hardware",
            new PluginManifestDto
            {
                SchemaVersion = PluginManifestValidator.SupportedSchemaVersion,
                Id = ReceiptPrinterId,
                Name = "Receipt Printer",
                Version = "1.0.0",
                Description = "Prints reservation tickets (new, updated, cancelled, and test) to local ESC/POS thermal printers via an outbound HTTPS pull agent.",
                Author = "OpenResto",
                HomepageUrl = "https://github.com/karanshukla/openresto/tree/main/plugins/receipt-printer",
                Transport = "pull",
                Events =
                [
                    PluginEventTypes.BookingCreated,
                    PluginEventTypes.BookingUpdated,
                    PluginEventTypes.BookingCancelled,
                ],
                Scopes =
                [
                    new ApiKeyScopeDto { Resource = ApiKeyScopes.Bookings, Access = ApiKeyScopes.Read },
                    new ApiKeyScopeDto { Resource = ApiKeyScopes.Guests, Access = ApiKeyScopes.Read },
                ],
                ConfigSchema =
                [
                    new PluginConfigFieldDto
                    {
                        Key = "printerAlias",
                        Label = "Printer alias",
                        Type = "string",
                        Required = true,
                        DefaultValue = JsonSerializer.SerializeToElement("bar"),
                        Placeholder = "bar",
                        Pattern = "^[A-Za-z0-9_-]{1,64}$",
                        HelpText = "Local alias mapped to a TCP printer address in the print agent's config.json (e.g. bar, kitchen).",
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "receiptLocale",
                        Label = "Receipt language",
                        Type = "select",
                        Required = true,
                        DefaultValue = JsonSerializer.SerializeToElement("en"),
                        Options = ["en", "nl", "de", "fr", "es"],
                        HelpText = "Language used for headings and labels on printed reservation receipts.",
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "includeSpecialRequests",
                        Label = "Include special requests",
                        Type = "boolean",
                        Required = false,
                        DefaultValue = JsonSerializer.SerializeToElement(true),
                        HelpText = "Print guest dietary notes and special requests on the ticket when guest access is enabled.",
                    },
                ],
                SetupSteps =
                [
                    "Save the one-time API key to a root-only file (mode 0600) on the host running openresto-print-agent.",
                    "Configure config.json with your OpenResto HTTPS origin and map the printer alias to your local ESC/POS printer (host:9100).",
                    "Start openresto-print-agent and verify the status indicator turns Online in OpenResto.",
                    "Click Test to print a sample receipt and check physical paper output before enabling automatic printing.",
                ],
            }
        ),
        (
            "hardware",
            new PluginManifestDto
            {
                SchemaVersion = PluginManifestValidator.SupportedSchemaVersion,
                Id = SmsGateId,
                Name = "SMS Gateway (Android)",
                Version = "0.1.0",
                Description = "Optional local Android SMS transport via the OpenResto pull agent.",
                Author = "OpenResto contributors",
                Transport = "pull",
                Events = [PluginEventTypes.BookingCreated, PluginEventTypes.BookingUpdated, PluginEventTypes.BookingCancelled],
                Scopes =
                [
                    new ApiKeyScopeDto { Resource = ApiKeyScopes.Bookings, Access = ApiKeyScopes.Read },
                    new ApiKeyScopeDto { Resource = ApiKeyScopes.Guests, Access = ApiKeyScopes.Read },
                ],
                ConfigSchema =
                [
                    new PluginConfigFieldDto
                    {
                        Key = "collectGuestPhone",
                        Label = "Ask guests for their phone number",
                        Type = "boolean",
                        Required = false,
                        DefaultValue = JsonSerializer.SerializeToElement(false),
                        HelpText = "Show the optional phone field when this plugin is enabled at the location.",
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "sendConfirmation",
                        Label = "Send booking confirmation",
                        Type = "boolean",
                        Required = false,
                        DefaultValue = JsonSerializer.SerializeToElement(false),
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "sendUpdate",
                        Label = "Send booking changes",
                        Type = "boolean",
                        Required = false,
                        DefaultValue = JsonSerializer.SerializeToElement(false),
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "sendCancellation",
                        Label = "Send cancellation",
                        Type = "boolean",
                        Required = false,
                        DefaultValue = JsonSerializer.SerializeToElement(false),
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "smsLocale",
                        Label = "SMS language",
                        Type = "select",
                        Required = true,
                        DefaultValue = JsonSerializer.SerializeToElement("en"),
                        Options = ["en", "nl", "de", "fr", "es"],
                        HelpText = "Default language for all reservation SMS messages. Leave templates empty to use translated defaults.",
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "confirmationTemplate",
                        Label = "Confirmation message",
                        Type = "string",
                        Required = false,
                        Placeholder = "Leave empty for translated default",
                        HelpText = "Optional custom text (max 500 characters). Variables: {restaurant}, {date}, {time}, {guests}, {reference}.",
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "updateTemplate",
                        Label = "Updated reservation message",
                        Type = "string",
                        Required = false,
                        Placeholder = "Leave empty for translated default",
                        HelpText = "Optional custom text (max 500 characters). Variables: {restaurant}, {date}, {time}, {guests}, {reference}.",
                    },
                    new PluginConfigFieldDto
                    {
                        Key = "cancellationTemplate",
                        Label = "Cancellation message",
                        Type = "string",
                        Required = false,
                        Placeholder = "Leave empty for translated default",
                        HelpText = "Optional custom text (max 500 characters). Variables: {restaurant}, {date}, {time}, {guests}, {reference}.",
                    },
                ],
                SetupSteps =
                [
                    "Install SMSGate on Android and grant the SMS permission. If blocked, allow restricted settings for this app in Android app info.",
                    "Disable battery optimization for SMSGate and enable Start on boot.",
                    "Enable Local Server. Use a private LAN or VPN with a stable address; never expose HTTP Basic authentication publicly.",
                    "Install the agent and save its API token and gateway password in private files (0600). Configure a consenting test recipient.",
                    "Keep sendBookings false initially. Start the agent and use the plugin Test action; verify physical SMS receipt before enabling booking messages.",
                ],
            }
        ),
    ];

    public static IReadOnlyList<(string Category, PluginManifestDto Manifest)> All => Entries;

    public static (string Category, PluginManifestDto Manifest)? FindById(string? catalogId)
    {
        if (string.IsNullOrWhiteSpace(catalogId)) return null;
        string normalized = catalogId.Trim().ToLowerInvariant();
        foreach ((string category, PluginManifestDto manifest) in Entries)
        {
            if (string.Equals(manifest.Id, normalized, StringComparison.Ordinal))
            {
                return (category, manifest);
            }
        }
        return null;
    }
}
