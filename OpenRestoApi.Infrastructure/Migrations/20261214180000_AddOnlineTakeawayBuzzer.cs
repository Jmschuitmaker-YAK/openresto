using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.EntityFrameworkCore.Migrations;
using OpenRestoApi.Infrastructure.Persistence;

namespace OpenRestoApi.Migrations;

[DbContext(typeof(AppDbContext))]
[Migration("20261214180000_AddOnlineTakeawayBuzzer")]
public sealed class AddOnlineTakeawayBuzzer : Migration
{
    protected override void Up(MigrationBuilder b) =>
        b.Sql("ALTER TABLE PrintJobs ADD COLUMN OnlineTakeawayBuzzer INTEGER NOT NULL DEFAULT 0;");

    protected override void Down(MigrationBuilder b) =>
        throw new NotSupportedException("Retain print job metadata and roll back code only.");
}
