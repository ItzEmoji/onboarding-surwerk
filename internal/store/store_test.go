package store

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// forEachStore runs the same test against both implementations.
func forEachStore(t *testing.T, test func(*testing.T, Store)) {
	t.Run("Memory", func(t *testing.T) { test(t, NewMemory()) })
	t.Run("MySQL", func(t *testing.T) { test(t, openTestMySQL(t)) })
}

func openTestMySQL(t *testing.T) *MySQL {
	t.Helper()
	db := emptyTestMySQL(t)
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if pending, err := db.Pending(context.Background()); err != nil || pending != 0 {
		t.Fatalf("%d migrations are still pending, %v", pending, err)
	}
	return db
}

// emptyTestMySQL returns the test database without any table.
func emptyTestMySQL(t *testing.T) *MySQL {
	t.Helper()
	dsn := os.Getenv("SURRWERK_TEST_DSN")
	if dsn == "" {
		t.Skip("SURRWERK_TEST_DSN is not set: the MySQL part of the storage tests does not run")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db, err := OpenMySQL(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// Every test starts with an empty schema of its own.
	for _, statement := range []string{
		"DROP DATABASE IF EXISTS " + cfg.DBName,
		"CREATE DATABASE " + cfg.DBName,
	} {
		if _, err := db.db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	db.db.SetMaxIdleConns(0) // drop connections that point at the old database
	db.db.SetMaxIdleConns(2)
	return db
}

func update(t *testing.T, s Store, fn func(*Tx) error) {
	t.Helper()
	if err := s.Update(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

func newCase(tx *Tx, number string) (model.Case, error) {
	employee := model.Employee{FirstName: "Lea", LastName: "Müller"}
	if err := tx.Employees.Insert(&employee); err != nil {
		return model.Case{}, err
	}
	c := model.Case{Number: number, Type: model.Onboarding, Status: model.CaseRunning,
		EmployeeID: employee.ID, CreatedAt: time.Now()}
	return c, tx.Cases.Insert(&c)
}

func TestStore_SavesAndReturnsAllKindsOfFields(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		at := time.Date(2027, 2, 1, 7, 30, 0, 123456000, time.UTC)
		update(t, s, func(tx *Tx) error {
			employee := model.Employee{FirstName: "Zoë", LastName: "Müller", EntryDate: "2027-02-01", Workload: 80, IBANInvalid: true}
			if err := tx.Employees.Insert(&employee); err != nil {
				return err
			}
			c := model.Case{Number: "EIN-2027-0001", EmployeeID: employee.ID, CreatedAt: at}
			if err := tx.Cases.Insert(&c); err != nil {
				return err
			}
			token := model.Token{CaseID: c.ID, StartedAt: at}
			if err := tx.Tokens.Insert(&token); err != nil {
				return err
			}
			return tx.Tickets.Insert(&model.Ticket{Number: "EIN-2027-0001-01", CaseID: c.ID, TokenID: token.ID,
				Data: map[string]string{"ort": "Zürich"}, CreatedAt: at})
		})
		err := s.View(context.Background(), func(tx *Tx) error {
			employee, err := One(tx.Employees, Eq{"first_name": "Zoë"})
			if err != nil {
				return err
			}
			if employee.EntryDate != "2027-02-01" || employee.Workload != 80 || !employee.IBANInvalid || employee.PersonnelNo != "" {
				t.Errorf("employee came back changed: %+v", employee)
			}
			ticket, err := One(tx.Tickets, Eq{"number": "EIN-2027-0001-01"})
			if err != nil {
				return err
			}
			if ticket.Data["ort"] != "Zürich" || !ticket.CreatedAt.Equal(at) || !ticket.DueAt.IsZero() {
				t.Errorf("ticket came back changed: %+v", ticket)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestStore_ErrorRollsBackEverything(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		failure := errors.New("stop")
		err := s.Update(context.Background(), func(tx *Tx) error {
			if err := tx.Locations.Insert(&model.Location{Name: "Headquarters"}); err != nil {
				return err
			}
			if _, err := tx.Next("nummer"); err != nil {
				return err
			}
			return failure
		})
		if !errors.Is(err, failure) {
			t.Fatalf("got error %v, want %v", err, failure)
		}
		update(t, s, func(tx *Tx) error {
			if found, err := tx.Locations.Find(nil); err != nil || len(found) != 0 {
				t.Errorf("found %v (error %v) after rollback, want nothing", found, err)
			}
			if value, err := tx.Next("nummer"); err != nil || value != 1 {
				t.Errorf("counter is %d (error %v) after rollback, want 1", value, err)
			}
			return nil
		})
	})
}

func TestStore_FindUpdateDeleteAndLatest(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		update(t, s, func(tx *Tx) error {
			for _, name := range []string{"A", "B", "C"} {
				if err := tx.Locations.Insert(&model.Location{Name: name, Active: name != "B"}); err != nil {
					return err
				}
			}
			active, err := tx.Locations.Find(Eq{"active": true})
			if err != nil || len(active) != 2 || active[0].Name != "A" || active[1].Name != "C" {
				t.Errorf("active locations = %v (error %v), want A and C", active, err)
			}
			latest, err := tx.Locations.Latest(nil, 2)
			if err != nil || len(latest) != 2 || latest[0].Name != "C" {
				t.Errorf("latest = %v (error %v), want C and B", latest, err)
			}
			if err := tx.Locations.Update(active[0]); err != nil {
				t.Errorf("saving an unchanged row failed: %v", err)
			}
			if err := tx.Locations.Delete(active[0].ID); err != nil {
				return err
			}
			if _, err := tx.Locations.Get(active[0].ID); !errors.Is(err, ErrNotFound) {
				t.Errorf("deleted row: got error %v, want ErrNotFound", err)
			}
			if err := tx.Locations.Update(active[0]); !errors.Is(err, ErrNotFound) {
				t.Errorf("update of a deleted row: got error %v, want ErrNotFound", err)
			}
			return nil
		})
	})
}

func TestStore_UniqueColumnRejectsDuplicatesButAllowsManyEmpty(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		update(t, s, func(tx *Tx) error {
			for range 2 {
				if err := tx.Employees.Insert(&model.Employee{}); err != nil {
					t.Errorf("employee without personnel number: %v", err)
				}
			}
			if without, err := tx.Employees.Find(Eq{"personnel_no": ""}); err != nil || len(without) != 2 {
				t.Errorf("found %d employees without number (error %v), want 2", len(without), err)
			}
			if err := tx.Users.Insert(&model.User{Key: "local:1"}); err != nil {
				return err
			}
			if err := tx.Users.Insert(&model.User{Key: "local:1"}); !errors.Is(err, ErrConflict) {
				t.Errorf("second user with the same key: got error %v, want ErrConflict", err)
			}
			return nil
		})
	})
}

func TestStore_ReturnedRowsAreIndependentCopies(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		update(t, s, func(tx *Tx) error {
			profile := model.RoleProfile{Name: "Büro", Groups: []string{"GG_Office"}}
			if err := tx.RoleProfiles.Insert(&profile); err != nil {
				return err
			}
			profile.Groups[0] = "changed"
			stored, err := tx.RoleProfiles.Get(profile.ID)
			if err != nil {
				return err
			}
			if stored.Groups[0] != "GG_Office" {
				t.Errorf("stored group is %q, want GG_Office", stored.Groups[0])
			}
			return nil
		})
	})
}

// Two paths that change the same case at the same time must not lose a change.
func TestStore_LockSerialisesChangesToOneCase(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		var c model.Case
		update(t, s, func(tx *Tx) (err error) {
			c, err = newCase(tx, "EIN-2027-0001")
			return err
		})
		const writers = 8
		var group sync.WaitGroup
		for range writers {
			group.Go(func() {
				err := s.Update(context.Background(), func(tx *Tx) error {
					// This earlier read must not freeze the view of the data.
					if _, err := tx.Cases.Find(nil); err != nil {
						return err
					}
					locked, err := tx.Cases.Lock(c.ID)
					if err != nil {
						return err
					}
					locked.TicketCount++
					return tx.Cases.Update(locked)
				})
				if err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
		update(t, s, func(tx *Tx) error {
			stored, err := tx.Cases.Get(c.ID)
			if err == nil && stored.TicketCount != writers {
				t.Errorf("ticket count is %d, want %d", stored.TicketCount, writers)
			}
			return err
		})
	})
}

func TestStore_CounterGivesEveryNumberOnce(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		const callers = 10
		numbers := make(chan int64, callers)
		var group sync.WaitGroup
		for range callers {
			group.Go(func() {
				var number int64
				err := s.Update(context.Background(), func(tx *Tx) (err error) {
					number, err = tx.Next("EIN-2027")
					return err
				})
				if err != nil {
					t.Error(err)
				}
				numbers <- number
			})
		}
		group.Wait()
		close(numbers)
		seen := map[int64]bool{}
		for number := range numbers {
			if seen[number] || number < 1 || number > callers {
				t.Errorf("number %d is a duplicate or out of range", number)
			}
			seen[number] = true
		}
	})
}

func TestStore_ViewRefusesChangesAndLocks(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		location := model.Location{Name: "Headquarters"}
		update(t, s, func(tx *Tx) error { return tx.Locations.Insert(&location) })
		for name, fn := range map[string]func(*Tx) error{
			"Lock":   func(tx *Tx) error { _, err := tx.Locations.Lock(location.ID); return err },
			"Insert": func(tx *Tx) error { return tx.Locations.Insert(&model.Location{Name: "Werk"}) },
			"Update": func(tx *Tx) error { return tx.Locations.Update(location) },
			"Delete": func(tx *Tx) error { return tx.Locations.Delete(location.ID) },
			"Next":   func(tx *Tx) error { _, err := tx.Next("test"); return err },
		} {
			if err := s.View(context.Background(), fn); err == nil {
				t.Errorf("%s worked in a transaction that only reads", name)
			}
		}
	})
}

func TestMySQL_MigrationsCanRunAgain(t *testing.T) {
	db := openTestMySQL(t)
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	version, err := db.SchemaVersion(context.Background())
	if err != nil || version == "" {
		t.Errorf("schema version = %q (error %v), want the newest file name", version, err)
	}
}

func TestStore_APITokens(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		at := time.Date(2027, 1, 11, 7, 0, 0, 0, time.UTC)
		token := model.APIToken{Kind: model.ServiceToken, Name: "Forms", Hash: strings.Repeat("a", 64), Permissions: []model.Permission{model.CreateCases}, Scheme: model.TokenScheme,
			AllowedFrom: []string{"192.0.2.0/24"}, HRConfirmation: true, ValidFrom: at,
			Restrictions: model.Restrictions{CaseType: model.Onboarding, Departments: []int64{2}, Lanes: []model.Role{model.RoleIT}, OnlyAssigned: true, DeniedFrom: []string{"2001:db8::/32"}, PerMinute: 30}, CreatedAt: at, ExpiresAt: at.AddDate(0, 0, 90)}
		update(t, s, func(tx *Tx) error {
			owner := model.User{Type: model.AccountLocal, Key: "local:1", Username: "admin", Name: "Admin", Active: true}
			if err := tx.Users.Insert(&owner); err != nil {
				return err
			}
			token.OwnerID = owner.ID
			return tx.APITokens.Insert(&token)
		})
		update(t, s, func(tx *Tx) error {
			got, err := One(tx.APITokens, Eq{"hash": token.Hash, "revoked": false})
			if err != nil || !reflect.DeepEqual(got, token) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, token)
			}
			got.LastUsedAt, got.Revoked = at, true
			return tx.APITokens.Update(got)
		})
	})
}

func TestStore_Pictures(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		picture := model.Picture{Data: strings.Repeat("A", 200_000), CheckAt: time.Date(2027, 1, 11, 7, 0, 0, 0, time.UTC)}
		update(t, s, func(tx *Tx) error {
			user := model.User{Type: model.AccountLocal, Key: "local:1", Username: "anna", Name: "Anna", Active: true, PictureSource: model.OwnPicture, Picture: "0123456789abcdef"}
			err := tx.Users.Insert(&user)
			picture.UserID = user.ID
			return errors.Join(err, tx.Pictures.Insert(&picture))
		})
		update(t, s, func(tx *Tx) error {
			user, err := One(tx.Users, Eq{"picture_source": model.OwnPicture})
			got, pictureErr := One(tx.Pictures, Eq{"user_id": user.ID})
			if err != nil || pictureErr != nil || user.PictureURL() == "" || got != picture {
				t.Errorf("got user %+v, %v, %v", user, err, pictureErr)
			}
			return tx.Pictures.Delete(got.ID)
		})
	})
}

func TestStore_SCIM(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		at := time.Date(2027, 1, 11, 7, 0, 0, 0, time.UTC)
		user := model.User{Type: model.AccountSSO, Key: "sso:a#1", LinkedTo: 7, Username: "nora", Name: "Nora", GroupRoles: []model.Role{model.RoleHR}, Active: true,
			SCIM: model.SCIMProfile{UserName: "Nora", GivenName: "Nora", Deleted: true, Meta: model.SCIMMeta{CreatedAt: at, ChangedAt: at}}}
		group := model.SCIMGroup{Name: "G", ExternalID: "g-1", CreatedAt: at, ChangedAt: at}
		update(t, s, func(tx *Tx) error {
			if err := tx.Users.Insert(&user); err != nil {
				return err
			}
			group.Members = []int64{user.ID}
			return tx.SCIMGroups.Insert(&group)
		})
		update(t, s, func(tx *Tx) error {
			gotUser, err := tx.Users.Get(user.ID)
			if err != nil || !reflect.DeepEqual(gotUser.SCIM, user.SCIM) || !reflect.DeepEqual(gotUser.GroupRoles, user.GroupRoles) || gotUser.LinkedTo != 7 {
				t.Errorf("got %+v, %v\nwant %+v", gotUser, err, user)
			}
			gotGroup, err := tx.SCIMGroups.Get(group.ID)
			if err != nil || !reflect.DeepEqual(gotGroup, group) {
				t.Errorf("got %+v, %v\nwant %+v", gotGroup, err, group)
			}
			return nil
		})
	})
}

func TestComments_BelongToATicketOrACase(t *testing.T) {
	forEachStore(t, func(t *testing.T, data Store) {
		at := time.Date(2027, 2, 1, 8, 0, 0, 0, time.UTC)
		var id int64
		err := data.Update(t.Context(), func(tx *Tx) error {
			employee := model.Employee{PersonnelNo: "77001", FirstName: "Lea", LastName: "Muster"}
			if err := tx.Employees.Insert(&employee); err != nil {
				return err
			}
			c := model.Case{Number: "EIN-2027-7001", Type: model.Onboarding, Status: model.CaseRunning, EmployeeID: employee.ID, CreatedAt: at}
			if err := tx.Cases.Insert(&c); err != nil {
				return err
			}
			comment := model.Comment{CaseID: c.ID, Author: "Lina Vogt", Text: "About the case", CreatedAt: at}
			err := tx.Comments.Insert(&comment)
			id = comment.ID
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		err = data.Update(t.Context(), func(tx *Tx) error {
			comment, err := tx.Comments.Lock(id)
			if err != nil {
				return err
			}
			if comment.TicketID != 0 || comment.CaseID == 0 || !comment.EditedAt.IsZero() {
				t.Errorf("read %+v", comment)
			}
			comment.EditedAt = at.Add(time.Hour)
			return tx.Comments.Update(comment)
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestAnswers_OneKeyBelongsToOneRequest(t *testing.T) {
	forEachStore(t, func(t *testing.T, data Store) {
		insert := func() error {
			return data.Update(t.Context(), func(tx *Tx) error {
				return tx.Answers.Insert(&model.StoredAnswer{Name: strings.Repeat("a", 64), Request: strings.Repeat("b", 64), CreatedAt: time.Date(2027, 2, 1, 8, 0, 0, 0, time.UTC)})
			})
		}
		if err := insert(); err != nil {
			t.Fatal(err)
		}
		if err := insert(); !errors.Is(err, ErrConflict) {
			t.Errorf("the second request got %v", err)
		}
	})
}
