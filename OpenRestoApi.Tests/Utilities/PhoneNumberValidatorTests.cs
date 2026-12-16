using OpenRestoApi.Core.Application.Exceptions;
using OpenRestoApi.Core.Application.Utilities;

namespace OpenRestoApi.Tests.Utilities;

public class PhoneNumberValidatorTests
{
    [Theory]
    [InlineData(null, null)]
    [InlineData("", null)]
    [InlineData("  ", null)]
    [InlineData("+1 202-555-0123", "+12025550123")]
    [InlineData("0012025550123", "+12025550123")]
    public void NormalizeOptional_AcceptsInternationalOrMissing(string? input, string? expected)
        => Assert.Equal(expected, PhoneNumberValidator.NormalizeOptional(input));

    [Theory]
    [InlineData("0612345678")]
    [InlineData("+0123456789")]
    [InlineData("+12025550123 ext 2")]
    [InlineData("+1+2025550123")]
    [InlineData("+1234567890123456")]
    [InlineData("++")]
    [InlineData("+")]
    public void NormalizeOptional_RejectsInvalid(string input)
        => Assert.Equal(ErrorCodes.BookingPhoneInvalid,
            Assert.Throws<ValidationException>(() => PhoneNumberValidator.NormalizeOptional(input)).Code);
}
