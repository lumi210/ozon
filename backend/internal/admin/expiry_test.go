package admin

import (
	"encoding/json"
	"testing"
	"time"

	"ozon-erp/backend/internal/model"
)

func TestExpiringMembershipUsers(t *testing.T) {
	f := newFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	past, soon, later := now.Add(-time.Hour), now.Add(time.Hour), now.Add(2*time.Hour)
	end, beyond := now.AddDate(0, 0, 7), now.AddDate(0, 0, 7).Add(time.Minute)
	seeds := []struct {
		name    string
		level   int64
		expiry  *time.Time
		status  int64
		deleted *time.Time
	}{
		{"expired", 1, &past, 1, nil},
		{"at-now", 1, &now, 1, nil},
		{"soon", 1, &soon, 1, nil},
		{"frozen", 2, &later, 0, nil},
		{"at-seven-days", 1, &end, 1, nil},
		{"after-seven-days", 1, &beyond, 1, nil},
		{"no-membership", 0, &soon, 1, nil},
		{"no-expiry", 1, nil, 1, nil},
		{"deleted", 1, &soon, 1, &past},
	}
	for _, seed := range seeds {
		user := model.User{Mobile: seed.name, InviteCode: seed.name, Nickname: seed.name, VipLevel: seed.level, VipExpireAt: seed.expiry, Status: 1, DeletedAt: seed.deleted}
		if err := f.app.DB.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		// GORM's default status is 1, so explicitly preserve the frozen fixture.
		if seed.status == 0 {
			if err := f.app.DB.Model(&user).Update("status", 0).Error; err != nil {
				t.Fatal(err)
			}
		}
	}

	// Test exact boundaries against one fixed instant, independent of request latency.
	var count int64
	q := f.app.DB.Model(&model.User{}).Where("deleted_at IS NULL")
	if err := expiringVIPUsers(q, now).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("expected (now, now+7 days] to contain 3 users: count=%d err=%v", count, err)
	}

	read := func(path string) ([]model.User, int) {
		t.Helper()
		result := data(t, f.request(path, f.token1, nil))
		var users []model.User
		var total int
		if err := json.Unmarshal(result["list"], &users); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(result["total"], &total); err != nil {
			t.Fatal(err)
		}
		return users, total
	}
	path := "/admin.api.tenant/lists?membership=expiring_soon&page_size=2"
	users, total := read(path)
	if total != 3 || len(users) != 2 || users[0].Nickname != "soon" || users[1].Nickname != "frozen" || users[1].Status != 0 {
		t.Fatalf("unexpected expiry ordering/filter: total=%d users=%+v", total, users)
	}
	users, total = read(path + "&page=2")
	if total != 3 || len(users) != 1 || users[0].Nickname != "at-seven-days" {
		t.Fatalf("unexpected second page: total=%d users=%+v", total, users)
	}
	users, total = read(path + "&keyword=frozen&status=0")
	if total != 1 || len(users) != 1 || users[0].Nickname != "frozen" {
		t.Fatalf("expiry filter does not compose with user filters: total=%d users=%+v", total, users)
	}
	_, total = read("/admin.api.tenant/lists")
	if total != len(seeds) { // Includes the fixture tenant, excludes the deleted user.
		t.Fatalf("ordinary user list changed: total=%d", total)
	}
	if err := f.app.DB.Model(&model.User{}).Where("vip_level > 0").Update("vip_level", 0).Error; err != nil {
		t.Fatal(err)
	}
	users, total = read(path)
	if total != 0 || len(users) != 0 {
		t.Fatalf("expected empty expiry list: total=%d users=%+v", total, users)
	}
}
