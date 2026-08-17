package service

import (
	"testing"

	"qilianpatrol/internal/domain"
)

// TestEastWestDistanceDrivesDedupAndNearest checks the two rules that depend on
// how far apart two coordinates are, using points that differ only in longitude:
// a second fire report from ~438 m away is the same incident, and the nearest
// patroller to an event is the one ~351 m east rather than the one ~445 m north.
func TestEastWestDistanceDrivesDedupAndNearest(t *testing.T) {
	c, _ := testContainer(t, testConfig())

	base := domain.GeoPoint{Lat: 38.0, Lon: 100.0}
	east := domain.GeoPoint{Lat: 38.0, Lon: 100.005}
	if d := base.DistanceMeters(east); d < 400 || d > 480 {
		t.Fatalf("distance of a 0.005 degree longitude step at 38N = %.1fm, want about 438m", d)
	}
	if d := base.DistanceMeters(domain.GeoPoint{Lat: 38.004, Lon: 100.0}); d < 410 || d > 480 {
		t.Fatalf("distance of a 0.004 degree latitude step = %.1fm, want about 445m", d)
	}

	// Two patrollers report the same fire from either side of the ridge; the
	// second report is within the dedup radius and must join the first.
	r1, err := c.FireSvc.Report(ReportFireInput{ReporterID: "o1", Loc: base})
	if err != nil {
		t.Fatal(err)
	}
	if !r1.Created {
		t.Fatal("first report must create a fire")
	}
	r2, err := c.FireSvc.Report(ReportFireInput{ReporterID: "o2", Loc: east})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Created {
		t.Fatal("a report about 438m away inside the dedup window must not create a second fire")
	}
	if r2.Fire.ID != r1.Fire.ID {
		t.Fatalf("duplicate report references %s, want %s", r2.Fire.ID, r1.Fire.ID)
	}
	if len(r2.Fire.Collaborators) != 1 || r2.Fire.Collaborators[0].OfficerID != "o2" {
		t.Fatalf("collaborators = %+v, want o2 recorded once", r2.Fire.Collaborators)
	}
	if n := len(c.Fire.List()); n != 1 {
		t.Fatalf("stored fires = %d, want 1", n)
	}

	// Nearest-patroller selection over the same geometry.
	c.Dispatch.RegisterOfficer("east", "East", domain.GeoPoint{Lat: 38.0, Lon: 100.004})
	c.Dispatch.RegisterOfficer("north", "North", domain.GeoPoint{Lat: 38.004, Lon: 100.0})
	ev, err := c.TrespassSvc.Report(ReportTrespassInput{
		ReporterID: "h1", GridID: "g1", Loc: base, Description: "cattle at the fence",
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, officer, err := c.TrespassSvc.AssignNearest(ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if officer != "east" {
		t.Fatalf("nearest patroller = %s, want east (about 351m against about 445m)", officer)
	}
	if updated.AssignedTo != "east" || updated.Status != domain.TrespassAssigned {
		t.Fatalf("event assignedTo=%s status=%s", updated.AssignedTo, updated.Status)
	}
}
