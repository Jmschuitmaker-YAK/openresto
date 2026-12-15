using OpenRestoApi.Core.Application.Exceptions;

namespace OpenRestoApi.Core.Application.Utilities;

/// <summary>Optional international SMS address. No implicit default country or number lookup.</summary>
public static class PhoneNumberValidator
{
    public const int MaxInputLength = 32;

    public static string? NormalizeOptional(string? input)
    {
        if (string.IsNullOrWhiteSpace(input)) return null;
        if (input.Length > MaxInputLength || input.Any(c =>
            !char.IsAsciiDigit(c) && c is not ('+' or ' ' or '-' or '(' or ')')))
            throw Invalid();

        string number = string.Concat(input.Where(c => char.IsAsciiDigit(c) || c == '+'));
        if (number.StartsWith("00", StringComparison.Ordinal))
            number = "+" + number[2..];

        if (number.Length is < 3 or > 16 || number[0] != '+' ||
            number[1] == '0' || !number[1..].All(char.IsAsciiDigit))
            throw Invalid();

        return number;
    }

    private static ValidationException Invalid() =>
        new("Enter a phone number including its international country code.")
        { Code = ErrorCodes.BookingPhoneInvalid };
}
