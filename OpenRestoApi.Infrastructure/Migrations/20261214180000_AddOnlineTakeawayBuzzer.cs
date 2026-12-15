using Microsoft.EntityFrameworkCore.Infrastructure;
using Microsoft.EntityFrameworkCore.Migrations;
using OpenRestoApi.Infrastructure.Persistence;

namespace OpenRestoApi.Migrations;

[DbContext(typeof(AppDbContext))]
[Migration("20261214180000_AddOnlineTakeawayBuzzer")]
public sealed class AddOnlineTakeawayBuzzer : Migration
{
    protected override void Up(MigrationBuilder b) =>
        b.Sql("""
            ALTER TABLE PrintJobs ADD COLUMN OnlineTakeawayBuzzer INTEGER NOT NULL DEFAULT 0;
            ALTER TABLE PrintJobs ADD COLUMN ReservationBuzzer INTEGER NOT NULL DEFAULT 0;
            DROP TRIGGER PrintBookingCreated;
            CREATE TRIGGER PrintBookingCreated AFTER INSERT ON Bookings
            BEGIN
                INSERT INTO PrintJobs (Id, AgentId, RestaurantId, Kind, BookingRef, CustomerName, SpecialRequests, Seats, BookingDate, Timezone, RestaurantName, Printer, Locale, CreatedAt, AvailableAt, ReservationBuzzer)
            SELECT lower(hex(randomblob(16))), a.Id, NEW.RestaurantId, 'created', substr(NEW.BookingRef,1,100), substr(coalesce(NEW.CustomerName,''),1,200), substr(coalesce(NEW.SpecialRequests,''),1,500), NEW.Seats, NEW.Date, r.Timezone, substr(r.Name,1,200), a.Printer, a.Locale, unixepoch(), unixepoch(), 1
            FROM PrintAgents a JOIN Restaurants r ON r.Id=a.RestaurantId
            WHERE a.RestaurantId=NEW.RestaurantId AND a.Active=1 AND a.Enabled=1 AND r.IsArchived=0 AND (NEW.IsCancelled=0 AND NEW.Status='Booked');
            END;
            """);

    protected override void Down(MigrationBuilder b) =>
        throw new NotSupportedException("Retain print job metadata and roll back code only.");
}
