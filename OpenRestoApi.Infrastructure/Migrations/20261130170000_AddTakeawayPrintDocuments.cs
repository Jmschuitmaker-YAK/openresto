using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.EntityFrameworkCore.Migrations;
using OpenRestoApi.Infrastructure.Persistence;
namespace OpenRestoApi.Migrations;

// Additive only: no booking trigger or existing agent identity is replaced.
[DbContext(typeof(AppDbContext))]
[Migration("20261130170000_AddTakeawayPrintDocuments")]
public sealed class AddTakeawayPrintDocuments : Migration
{
    protected override void Up(MigrationBuilder b) => b.Sql("""
        ALTER TABLE PrintJobs ADD COLUMN DocumentType TEXT NOT NULL DEFAULT 'reservation';
        ALTER TABLE PrintJobs ADD COLUMN SourceKey TEXT NULL;
        ALTER TABLE PrintJobs ADD COLUMN PayloadHash TEXT NULL;
        ALTER TABLE PrintJobs ADD COLUMN PrintText TEXT NULL;
        ALTER TABLE PrintJobs ADD COLUMN ExpiresAt INTEGER NULL;
        CREATE UNIQUE INDEX IX_PrintJobs_TakeawaySource ON PrintJobs(SourceKey) WHERE DocumentType='takeaway';
        """);
    protected override void Down(MigrationBuilder b) => throw new NotSupportedException("Keep print tombstones; roll back code only after disabling takeaway publication.");
}
