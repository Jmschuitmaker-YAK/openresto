using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.EntityFrameworkCore.Migrations;
using OpenRestoApi.Infrastructure.Persistence;

namespace OpenRestoApi.Migrations;

[DbContext(typeof(AppDbContext))]
[Migration("20261216020000_AddBookingSmsOptIn")]
public sealed class AddBookingSmsOptIn : Migration
{
    protected override void Up(MigrationBuilder migrationBuilder) =>
        migrationBuilder.AddColumn<bool>("SmsOptIn", "Bookings", "INTEGER", nullable: false, defaultValue: false);

    protected override void Down(MigrationBuilder migrationBuilder) =>
        throw new NotSupportedException("Retain SMS consent data and roll back code only.");
}
