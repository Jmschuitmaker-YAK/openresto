using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.EntityFrameworkCore.Migrations;
using OpenRestoApi.Infrastructure.Persistence;

namespace OpenRestoApi.Migrations;

[DbContext(typeof(AppDbContext))]
[Migration("20261216010000_AddBookingCustomerPhone")]
public sealed class AddBookingCustomerPhone : Migration
{
    protected override void Up(MigrationBuilder b) =>
        b.AddColumn<string>(name: "CustomerPhone", table: "Bookings", type: "TEXT",
            maxLength: 16, nullable: true);

    // Rebuilding Bookings on SQLite could destroy unrelated print triggers.
    protected override void Down(MigrationBuilder b) =>
        throw new NotSupportedException("Retain optional guest phone data and roll back code only.");
}
