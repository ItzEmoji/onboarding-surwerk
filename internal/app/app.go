// Package app connects the parts of the program: storage, business logic,
// directory, background work and web server.
package app

import (
	"cmp"
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/admin"
	"github.com/ItzEmoji/onboarding-surwerk/internal/config"
	"github.com/ItzEmoji/onboarding-surwerk/internal/demo"
	"github.com/ItzEmoji/onboarding-surwerk/internal/directory"
	"github.com/ItzEmoji/onboarding-surwerk/internal/metrics"
	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/notify"
	"github.com/ItzEmoji/onboarding-surwerk/internal/pictures"
	"github.com/ItzEmoji/onboarding-surwerk/internal/scim"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/sso"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/tickets"
	"github.com/ItzEmoji/onboarding-surwerk/internal/web"
)

// App is the running program.
type App struct {
	Tickets *tickets.Service
	Handler http.Handler
	// DemoToken gives access to the API in demo mode. Every start creates another one.
	DemoToken string
	// OpenSetup starts the program with the first-run setup if it is needed. It
	// hands every one-time code to keep, and an empty one when the setup is over.
	OpenSetup func(ctx context.Context, keep func(code string) error) (needed bool, err error)
	mail      *notify.Service
	accounts  *accounts.Service
	pictures  *pictures.Service
	admin     *admin.Service
	wake      chan struct{}
	working   sync.Mutex // timers and jobs allow one worker at a time
}

// Options select the parts that differ between normal operation and demo mode.
type Options struct {
	Store     store.Store
	Secrets   *secret.Box
	Now       func() time.Time
	Directory func(ctx context.Context) (directory.Directory, error)
	// Connect opens the directory with settings that are not stored yet.
	Connect   func(values settings.Values) (directory.Directory, error)
	Demo      bool
	ResetDemo func(ctx context.Context) error // demo mode with samples only
	Database  *admin.Database                 // not in demo mode
	File      *config.File                    // config.toml, or its stand-in in memory
	Language  texts.Language                  // from config.toml, English if it is empty
	Assets    fs.FS                           // demo mode only, see web.Options
}

// Clock returns the current time with the precision that MySQL can store.
func Clock() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// New connects the parts.
func New(options Options) (*App, error) {
	a := &App{wake: make(chan struct{}, 1)}
	counted := metrics.New(options.Store, options.Now)
	options.Store, options.Directory = counted.Store(options.Store), counted.Directory(options.Directory)
	a.Tickets = &tickets.Service{Store: options.Store, Secrets: options.Secrets, Now: options.Now,
		Directory: options.Directory, Wake: a.wakeUp}
	a.mail = &notify.Service{Store: options.Store, Secrets: options.Secrets, Now: options.Now}
	a.accounts = &accounts.Service{Store: options.Store, Directory: options.Directory, Now: options.Now, SignedIn: counted.SignIn, Synced: counted.Synced}
	a.pictures = pictures.New(options.Store, options.Now)
	loadDemo := a.loadDemo
	if options.ResetDemo != nil {
		loadDemo = options.ResetDemo
	}
	a.admin = &admin.Service{Store: options.Store, Secrets: options.Secrets, Directory: options.Directory, Connect: options.Connect,
		Mail: a.mail, Now: options.Now, File: options.File, Language: cmp.Or(options.Language, texts.English)}
	server, err := web.New(web.Options{
		SSO:      &sso.Service{Store: options.Store, Secrets: options.Secrets, Now: options.Now},
		SCIM:     (&scim.Service{Store: options.Store, Accounts: a.accounts, Now: options.Now}).Handler(),
		Tickets:  a.Tickets,
		Accounts: a.accounts,
		Pictures: a.pictures,
		Admin:    a.admin,
		LoadDemo: loadDemo,
		Demo:     options.Demo,
		Database: options.Database,
		Assets:   options.Assets,
		Metrics:  counted.Handler(),
	})
	if err != nil {
		return nil, err
	}
	a.OpenSetup = server.OpenSetup
	a.Handler = counted.Requests(server)
	return a, nil
}

// NewDemo returns the program in demo mode: data in memory and a simulated
// directory. It contains no code path to a database or an LDAP server. The
// assets are nil, except during work on the web interface.
func NewDemo(ctx context.Context, now func() time.Time, assets fs.FS) (*App, error) {
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		return nil, err
	}
	data := store.NewMemory()
	token := accounts.NewSecret()
	reset := func(ctx context.Context) error {
		// Build the samples aside and swap them in, so that no page ever shows
		// a half-loaded state.
		fresh := store.NewMemory()
		if err := demo.Load(ctx, &tickets.Service{Store: fresh, Secrets: box, Now: now, Directory: simulated(fresh)}); err != nil {
			return err
		}
		if err := storeDemoToken(ctx, fresh, now(), token); err != nil {
			return err
		}
		if err := keepLanguage(ctx, data, fresh); err != nil {
			return err
		}
		data.CopyFrom(fresh)
		return nil
	}
	if err := reset(ctx); err != nil {
		return nil, err
	}
	program, err := New(Options{Store: data, Secrets: box, Now: now, Directory: simulated(data), Connect: simulatedAlways(data), Demo: true, ResetDemo: reset, Assets: assets, File: config.NewDemoFile()})
	if err != nil {
		return nil, err
	}
	program.DemoToken = token
	return program, nil
}

// NewEmptyDemo returns the demo mode as a new installation, to show the setup.
func NewEmptyDemo(now func() time.Time, assets fs.FS) (*App, error) {
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		return nil, err
	}
	data := store.NewMemory()
	return New(Options{Store: data, Secrets: box, Now: now, Directory: simulated(data), Connect: simulatedAlways(data), Demo: true, Assets: assets,
		File: config.NewDemoFile()})
}

// keepLanguage copies the chosen language, so that a reset during a
// presentation does not change it.
func keepLanguage(ctx context.Context, from, to store.Store) error {
	var chosen []model.Setting
	err := from.View(ctx, func(tx *store.Tx) (err error) {
		chosen, err = tx.Settings.Find(store.Eq{"name": settings.Language})
		return err
	})
	if err != nil || len(chosen) == 0 {
		return err
	}
	return to.Update(ctx, func(tx *store.Tx) error {
		return tx.Settings.Insert(&model.Setting{Key: settings.Language, Value: chosen[0].Value})
	})
}

func storeDemoToken(ctx context.Context, data store.Store, now time.Time, secret string) error {
	return data.Update(ctx, func(tx *store.Tx) error {
		owner, err := store.One(tx.Users, store.Eq{"username": demo.Admin})
		if err != nil {
			return err
		}
		return accounts.StoreToken(tx, &model.APIToken{Kind: model.ServiceToken, Name: "Demo", OwnerID: owner.ID, Permissions: demoPermissions(),
			CreatedAt: now, ExpiresAt: now.AddDate(1, 0, 0)}, secret)
	})
}

func simulated(data store.Store) func(context.Context) (directory.Directory, error) {
	return func(context.Context) (directory.Directory, error) { return directory.Simulation{Store: data}, nil }
}

func simulatedAlways(data store.Store) func(settings.Values) (directory.Directory, error) {
	return func(settings.Values) (directory.Directory, error) { return directory.Simulation{Store: data}, nil }
}

// FromSettings returns the directory that the administrator has configured. It
// never falls back to the simulation: a step that only pretends to work would
// be worse than one that fails.
func FromSettings(data store.Store, box *secret.Box) func(context.Context) (directory.Directory, error) {
	return func(ctx context.Context) (directory.Directory, error) {
		var values settings.Values
		err := data.View(ctx, func(tx *store.Tx) (err error) {
			values, err = settings.Load(tx)
			return err
		})
		if err != nil {
			return nil, err
		}
		return Connect(data, box)(values)
	}
}

// Connect opens the directory with the given settings.
func Connect(data store.Store, box *secret.Box) func(settings.Values) (directory.Directory, error) {
	return func(values settings.Values) (directory.Directory, error) {
		if values.Bool(settings.LDAPSimulation) {
			return directory.Simulation{Store: data}, nil
		}
		password, err := box.Decrypt(values[settings.LDAPPassword])
		if err != nil {
			return nil, texts.Errorf(texts.ServicePasswordProblem, err)
		}
		return directory.NewLDAP(directory.Config{Host: values[settings.LDAPHost], Port: values.Int(settings.LDAPPort),
			CAFile: values[settings.LDAPCAFile], BaseDN: values[settings.LDAPBaseDN], TargetOU: values[settings.LDAPTargetOU],
			BindUser: values[settings.LDAPBindUser], Password: password})
	}
}

// loadDemo adds the sample data to an empty system. The samples run through
// the whole process, so they must not reach a real directory.
func (a *App) loadDemo(ctx context.Context) error {
	a.working.Lock()
	defer a.working.Unlock()
	d, err := a.Tickets.Directory(ctx)
	if err != nil {
		return err
	}
	if !d.Simulated() {
		return &tickets.Error{Code: tickets.Conflict, Message: texts.SampleOnlySimulated}
	}
	err = a.Tickets.Store.View(ctx, func(tx *store.Tx) error {
		cases, err := tx.Cases.Latest(nil, 1)
		if len(cases) > 0 {
			return &tickets.Error{Code: tickets.Conflict, Message: texts.SampleOnlyEmpty}
		}
		return err
	})
	if err != nil {
		return err
	}
	return demo.Load(ctx, a.Tickets)
}

func (a *App) runDue(ctx context.Context) error {
	a.working.Lock()
	defer a.working.Unlock()
	return a.Tickets.RunDue(ctx)
}

func (a *App) wakeUp() {
	select {
	case a.wake <- struct{}{}:
	default: // the worker already knows
	}
}

// syncInterval is how long somebody keeps the access after AD has disabled the
// account.
const syncInterval = 10 * time.Minute

// Work runs timers and jobs until the context ends. It looks for due work
// after every change and at the given interval.
func (a *App) Work(ctx context.Context, interval time.Duration) {
	// A slow mail server or directory must not hold up the process.
	var others sync.WaitGroup
	others.Go(func() { repeat(ctx, nil, interval, a.mail.SendDue) })
	others.Go(func() { repeat(ctx, nil, syncInterval, a.accounts.Sync) })
	others.Go(func() { repeat(ctx, nil, syncInterval, a.accounts.WarnBeforeExpiry) })
	others.Go(func() { repeat(ctx, a.pictures.Wake(), syncInterval, a.pictures.Refresh) })
	repeat(ctx, a.wake, interval, a.runDue)
	others.Wait()
}

func repeat(ctx context.Context, wake <-chan struct{}, interval time.Duration, work func(context.Context) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := work(ctx); err != nil && ctx.Err() == nil {
			slog.Error("Background work failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-ticker.C:
		}
	}
}

// demoPermissions are all but one: IBANs stay masked unless somebody asks for them.
func demoPermissions() []model.Permission {
	return slices.DeleteFunc(slices.Clone(model.Permissions), func(permission model.Permission) bool { return permission == model.ReadIBAN })
}
