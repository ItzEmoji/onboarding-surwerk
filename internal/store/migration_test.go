package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/process"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// createsTickets lists the elements that can have a ticket: human tasks, events
// that wait for a message, and the steps in Active Directory when they fail.
func createsTickets() (elements []process.Element) {
	for _, caseType := range []model.CaseType{model.Onboarding, model.Offboarding} {
		for _, element := range process.For(caseType).Elements {
			if element.IsHuman() || element.Kind == process.CatchEvent && element.Trigger == process.Message ||
				slices.Contains([]string{"T_AD", "T_Rechte", "T2_Sperren"}, element.ID) {
				elements = append(elements, element)
			}
		}
	}
	return elements
}

// The first release stored German words. This test fills its schema the way it
// did and then runs the later migrations, twice, because MySQL can stop in the
// middle of a file.
func TestMySQL_GermanValuesBecomeCodes(t *testing.T) {
	db := store.EmptyTestMySQL(t)
	ctx := context.Background()
	run := func(statement string, values ...any) {
		t.Helper()
		if err := db.Exec(ctx, statement, values...); err != nil {
			t.Fatalf("%v in %s", err, statement)
		}
	}
	run(`CREATE TABLE schema_migrations (version VARCHAR(100) PRIMARY KEY, applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6))`)
	if err := db.Apply(ctx, "0001_initial.sql"); err != nil {
		t.Fatal(err)
	}
	run(`INSERT INTO users VALUES (1, 'a', 'Finanzen Hausdienst', '', '', '["HR","Fachabteilung","IT","Hausdienst","Finanzen","Entwicklung","Administrator"]', TRUE), (2, 'b', 'B', '', '$2a$hash', '[]', TRUE)`)
	run(`INSERT INTO employees (id, first_name, last_name, job_function, workload, iban, iban_invalid, workplace, training_by, login, mail, initial_password, active)
		VALUES (1, 'Lea', 'Müller', '', 80, '', FALSE, '', '', '', '', '', TRUE)`)
	run(`INSERT INTO cases (id, number, type, status, employee_id, ticket_count, created_at, cancel_reason) VALUES (1, 'EIN-2027-0001', 'EIN', 'running', 1, 0, NOW(), '')`)
	run(`INSERT INTO process_tokens (id, case_id, element, via, active, started_at) VALUES (1, 1, 'T_Rolle', '', TRUE, NOW())`)
	ticket := func(number, element, title, role, status string) {
		t.Helper()
		run(`INSERT INTO tickets (number, case_id, token_id, element, title, role, assignee_id, personal, status, data, error, created_at, completed_by)
			VALUES (?, 1, 1, ?, ?, ?, 1, FALSE, ?, '{"comment":"Offen"}', '', NOW(), 'Anna Keller')`, number, element, title, role, status)
	}
	roles := []string{"HR", "Fachabteilung", "IT", "Hausdienst", "Finanzen", "Entwicklung", "Einführungsperson"}
	states := []string{"Offen", "In Bearbeitung", "Erledigt", "Fehlgeschlagen", "Abgebrochen"}
	elements := createsTickets()
	for i, element := range elements {
		ticket(element.ID, element.ID, element.Name, roles[i%len(roles)], states[i%len(states)])
	}
	run(`INSERT INTO comments (ticket_id, author, text, created_at) VALUES (1, 'Anna Keller', 'Erledigt von Finanzen', NOW())`)
	run(`INSERT INTO audit_log (at, case_id, element, actor, text) VALUES (NOW(), 1, '', 'System', 'Ticket für Hausdienst erstellt')`)
	run(`INSERT INTO devices (kind, model, serial, status) VALUES ('Laptop', 'A', '1', 'An Lager'), ('Mobiltelefon', 'B', '2', 'Reserviert'),
		('Laptop', 'C', '3', 'Ausgegeben'), ('Laptop', 'D', '4', 'Ausgemustert')`)
	run(`INSERT INTO outbox_messages (recipients, cc, subject, body, status, attempts, error, created_at) VALUES ('[]', '[]', '', '', 'Gespeichert', 0, '', NOW()),
		('[]', '[]', '', '', 'Wartet', 0, '', NOW()), ('[]', '[]', '', '', 'Gesendet', 0, '', NOW()), ('[]', '[]', '', '', 'Fehlgeschlagen', 0, '', NOW())`)
	run(`INSERT INTO settings (name, value) VALUES ('auth.group_roles', ?)`, "GG_HR = HR\r\nGG_IT=IT\r\nGG_Finanzen=Finanzen\nGG_HD=Hausdienst")
	run(`INSERT INTO settings (name, value) VALUES ('ldap.login_pattern', '{v}{nachname}.{vorname}'), ('mail.reminder', 'Guten Tag {vorgesetzte}, {name} {eintritt} {vorgang}')`)

	for _, file := range []string{"0002_language_codes.sql", "0003_english_placeholders.sql"} {
		if err := db.Apply(ctx, file); err != nil {
			t.Fatal(err)
		}
	}
	run(`DELETE FROM schema_migrations WHERE version > '0001_initial.sql'`)
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	run(`DELETE FROM schema_migrations WHERE version = '0005_existing_accounts.sql'`)
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	err := db.View(ctx, func(tx *store.Tx) error {
		user, err := tx.Users.Get(1)
		if err != nil {
			return err
		}
		if !slices.Equal(user.Roles, model.AssignableRoles) || user.Name != "Finanzen Hausdienst" {
			t.Errorf("the user became %+v", user)
		}
		if user.Type != model.AccountDomain || user.Key != "domain:name=a" || user.AutoCreated {
			t.Errorf("the account without a password became %+v", user)
		}
		if user, err = tx.Users.Get(2); err != nil || user.Type != model.AccountLocal || user.Key != "local:2" || user.PasswordHash == "" {
			t.Errorf("the account with a password became %+v (error %v)", user, err)
		}
		tickets, err := tx.Tickets.Find(nil)
		if err != nil {
			return err
		}
		wantRoles := []model.Role{model.RoleHR, model.RoleSupervisor, model.RoleIT, model.RoleFacility, model.RoleFinance, model.RoleDevelopment, model.RoleIntroducer}
		wantStates := []model.TicketStatus{model.TicketOpen, model.TicketInProgress, model.TicketDone, model.TicketFailed, model.TicketCancelled}
		for i, got := range tickets {
			if got.Title != elements[i].Title().String() || got.Role != wantRoles[i%len(wantRoles)] || got.Status != wantStates[i%len(wantStates)] {
				t.Errorf("the ticket for %s became %q, %q, %q", elements[i].ID, got.Title, got.Role, got.Status)
			}
			if got.AssigneeID != 1 || got.CompletedBy != "Anna Keller" || got.Data["comment"] != "Offen" {
				t.Errorf("the ticket for %s lost its owner or its input: %+v", elements[i].ID, got)
			}
		}
		comment, err := tx.Comments.Get(1)
		if err != nil || comment.Text != "Erledigt von Finanzen" {
			t.Errorf("the comment became %q (error %v)", comment.Text, err)
		}
		entry, err := tx.Log.Get(1)
		if err != nil || entry.Text != "Ticket für Hausdienst erstellt" {
			t.Errorf("the history became %q (error %v)", entry.Text, err)
		}
		devices, err := tx.Devices.Find(nil)
		if err != nil {
			return err
		}
		for i, want := range []model.DeviceStatus{model.DeviceInStock, model.DeviceReserved, model.DeviceIssued, model.DeviceRetired} {
			if devices[i].Status != want || (devices[i].Kind == model.Phone) != (i == 1) {
				t.Errorf("device %d became %+v, want %s", i, devices[i], want)
			}
		}
		messages, err := tx.Messages.Find(nil)
		if err != nil {
			return err
		}
		for i, want := range []model.MessageStatus{model.MessageStored, model.MessageQueued, model.MessageSent, model.MessageFailed} {
			if messages[i].Status != want {
				t.Errorf("message %d became %s, want %s", i, messages[i].Status, want)
			}
		}
		for name, want := range map[string]string{
			"auth.group_roles":   "GG_HR =hr\r\nGG_IT=it\r\nGG_Finanzen=finance\nGG_HD=facility",
			"ldap.login_pattern": "{initial}{lastname}.{firstname}",
			"mail.reminder":      "Guten Tag {supervisor}, {name} {start} {case}",
		} {
			if setting, err := store.One(tx.Settings, store.Eq{"name": name}); err != nil || setting.Value != want {
				t.Errorf("the setting %s became %q (error %v), want %q", name, setting.Value, err, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
