// Package texts contains the texts of the interface that come from Go code:
// messages, labels, instructions and history lines. Texts that belong to one
// page stand in its template. The names of statuses and roles are in package
// model, the titles of the process steps in package process.
//
// Log messages for administrators of the server stay in the code.
package texts

// Texts of internal/admin/first.go.
const (
	UserNameMissing    = "The user name is missing"
	CommandLine        = "Command line"
	AdminAccessCreated = "Administrator access set up: "
)

// Texts of internal/admin/login.go.
const (
	WrongLogin       = "The user name or password is wrong"
	PasswordLength   = "The password must have between 8 and 72 characters"
	DirectoryOffline = "Active Directory is not reachable. Local users can still sign in."
	NoAccess         = "Your account has no access yet. Please contact the administrators."
)

// Texts of internal/admin/sections.go.
const (
	No                       = "No"
	Yes                      = "Yes"
	EmptyValue               = "(empty)"
	Active                   = "Active"
	OnePerLine               = "One entry per line"
	UsersTitle               = "Users and roles"
	User                     = "User"
	UserName                 = "User name"
	AccountTypeLabel         = "Account type"
	AccountTypeHelp          = "Local: this application checks the password. Domain: Active Directory checks it."
	LastSignIn               = "Last sign-in"
	Never                    = "Never"
	ByMapping                = " (by mapping)"
	AlsoMapped               = "Already given by a mapping. A role that is ticked here stays even if the mapping ends."
	PasswordForLocal         = "A local account needs a password"
	NoPasswordForDomain      = "A domain account has no password here. Active Directory checks it."
	RolePrefix               = "Role: "
	Roles                    = "Roles"
	UsersHelp                = "Roles decide which tickets a person receives. Someone without a role can still be an onboarding buddy."
	PasswordHelp             = "8 to 72 characters. Only for a local account"
	PasswordSet              = "A password is set. Leave empty to keep it"
	UserNameRule             = "Please use only lower-case letters, digits, dots, hyphens and underscores"
	Email                    = "Email"
	EmailHelp                = "For internal notifications"
	NewPassword              = "New password"
	EmailInvalid             = "Email: This is not a valid address"
	LastAdministrator        = "At least one active local account with a password must keep the role Administrator, so that somebody can still sign in when Active Directory or the SSO provider fails"
	RoleProfiles             = "Role profiles"
	RoleProfile              = "Role profile"
	ADGroups                 = "AD groups"
	TrainingNeeded           = "Training required"
	RoleProfilesHelp         = "A role profile combines rights, software and access. Workshop and high voltage always require the confirmed safety training."
	Floors                   = "Floors"
	WorkshopAccess           = "Access to the workshop"
	ChargingAccess           = "Access to the charging station"
	HighVoltageWork          = "Work on high-voltage systems"
	Departments              = "Departments"
	Department               = "Department"
	IsDevelopment            = "Belongs to Development"
	DepartmentsHelp          = "For departments of Development, the process requires the non-disclosure agreement."
	Locations                = "Locations"
	Location                 = "Location"
	CostCentres              = "Cost centres"
	CostCentre               = "Cost centre"
	Number                   = "Number"
	NumberRule               = "Please enter 3 to 10 digits"
	Devices                  = "Devices"
	Device                   = "Device"
	Kind                     = "Kind"
	DeviceModel              = "Model"
	SerialNumber             = "Serial number"
	DevicesHelp              = "Reserved and issued devices change their status only through tickets."
	DeviceModelHelp          = "Manufacturer and type"
	DeviceInUse              = "Kind: The device is assigned to a person"
	Holidays                 = "Public holidays"
	Holiday                  = "Public holiday"
	Date                     = "Date"
	HolidaysHelp             = "Public holidays do not count as working days. Timers that are already running do not change."
	EntryExists              = ": This entry already exists"
	OnlyDeactivate           = "This entry can only be deactivated"
	DeletedList              = " deleted: "
	OnlyAdministratorsChange = "Only administrators can change settings"
	ChangedHidden            = ": changed (value hidden)"
	ChangedList              = " changed: "
	CreatedList              = " created: "
)

// Texts of internal/admin/settings.go.
const (
	NotSet             = "Not set yet"
	Settings           = "Settings"
	SimulationActive   = "Simulation mode is on. No connection to a server was made."
	DirectoryOK        = "Connection, sign-in and target OU are fine."
	AddressInvalid     = "This is not a valid email address"
	SMTPServerFirst    = "Please enter and save an SMTP server first"
	TestSubject        = "Test message from the onboarding platform"
	TestBody           = "This message confirms that sending works."
	SendingFailed      = "Sending failed: "
	TestSent           = "Test message sent to "
	SMTPOnFirst        = "Please switch on sending emails first"
	MessageNotOpen     = "This message has already been sent or is waiting to be sent"
	MessageQueuedAgain = "Message queued for sending again: "
	Database           = "Database"
	Password           = "Password"
	KeepPassword       = "Leave empty to keep the stored password"
	ConnectionFailed   = "The connection failed: "
	DatabaseConnection = "Database connection"
)

// Texts of internal/app/app.go.
const (
	ServicePasswordProblem = "Password of the service account: %w"
	SampleOnlySimulated    = "Sample data can only be loaded in simulation mode"
	SampleOnlyEmpty        = "Sample data can only be loaded while there are no cases"
)

// Texts of internal/directory/directory.go.
const (
	AccountNotFound     = "Account not found in the directory"
	DirectoryLoginWrong = "The login name or password is wrong"
)

// Texts of internal/directory/ldap.go.
const (
	BaseDNInvalid          = "The base DN “%s” is invalid"
	TargetOUInvalid        = "The target OU “%s” is invalid"
	TargetOUOutside        = "The target OU must be an organisational unit (OU=…) below the base DN"
	CAFileUnreadable       = "The CA file cannot be read: %w"
	CAFileInvalid          = "The CA file %s contains no certificate in PEM format"
	NoSecureConnection     = "No secure connection to %s: %w"
	ServiceLoginFailed     = "The service account could not sign in to Active Directory: %w"
	ServiceRightMissing    = "%s: The service account does not have the right to do this: %w"
	ActionSearch           = "Search in Active Directory"
	OutsideTargetOU        = "The object “%s” is outside the target OU and is not changed"
	TargetOUMissing        = "The target OU does not exist, or the service account may not read it"
	TargetOURight          = "The service account may not create users in the target OU. Please delegate the rights on the OU."
	ManagerNotFound        = "Supervisor “%s” not found in Active Directory. The attribute manager stays empty."
	ManagerNotInDomain     = "The supervisor has no domain account. The attribute manager in Active Directory stays empty."
	AccountResumed         = "Found the account from an earlier attempt and completed it."
	PersonnelNumberNeeded  = "An account cannot be created without a personnel number"
	PersonnelNumberTwice   = "Several accounts in Active Directory have the personnel number %s"
	PersonnelNumberOther   = "In Active Directory, the personnel number %s already belongs to the account “%s” with a different name"
	AccountInUse           = "The account “%s” with the personnel number %s is already in use"
	NoFreeLogin            = "No free login name was found"
	ActionCreate           = "Create account"
	AccountUnreadable      = "The new account cannot be read back"
	ActionUpdate           = "Complete account"
	ActionPassword         = "Set initial password"
	ActionEnable           = "Enable account"
	GroupUnknown           = "The group “%s” does not exist in the target OU, or its name is not unique"
	ActionAddToGroup       = "Add to group “"
	QuoteEnd               = "”"
	ActionDisable          = "Disable account"
	ActionRemoveFromGroup  = "Remove from group “"
	GroupsLeft             = "The account is disabled. These groups are outside the target OU and must be removed by hand in Active Directory: %s"
	ActionLogin            = "Sign-in to Active Directory"
	AccountOnlySimulated   = "The account was created in simulation mode and does not exist in Active Directory"
	AccountStateUnreadable = "The state of the account cannot be read. The service account probably lacks a read right."
	GUIDUnreadable         = "The account has no readable objectGUID"
	GUIDInvalid            = "“%s” is not a valid objectGUID"
)

// Texts of internal/iban/iban.go.
const (
	IBANMissing    = "The IBAN is missing"
	IBANCharacters = "The IBAN contains invalid characters"
	IBANStart      = "The IBAN must start with a country code and two check digits"
	IBANCountry    = "The country code of the IBAN is unknown"
	IBANLength     = "The IBAN must have exactly %[2]d characters for %[1]s, but has %[3]d"
	IBANChecksum   = "The checksum of the IBAN is wrong"
)

// Texts of internal/notify/notify.go.
const (
	NoRecipientAddress = "None of the recipients has an email address"
	SenderProblem      = "Sender: %w"
	SMTPOffline        = "SMTP server not reachable: %w"
	SMTPLoginProblem   = "SMTP sign-in: %w"
	RecipientProblem   = "Recipient %s: %w"
)

// Texts of internal/settings/settings.go.
const (
	SimulationMode            = "Simulation mode"
	SimulationModeHelp        = "Changes in Active Directory are only logged, not carried out."
	LDAPServerHelp            = "Full name as in the certificate, e.g. dc01.surrwerk.local"
	LDAPPortHelp              = "LDAPS uses 636. Unencrypted connections are not supported."
	CAFile                    = "CA file"
	CAFileHelp                = "Path to the certificate of the issuing authority (PEM). Empty: certificate store of Windows"
	BaseDN                    = "Base DN"
	BaseDNHelp                = "Domain in which supervisors and groups are searched, e.g. DC=surrwerk,DC=local"
	TargetOU                  = "Target OU"
	TargetOUHelp              = "Only objects in this OU are changed, e.g. OU=Surrwerk,DC=surrwerk,DC=local"
	ServiceAccount            = "Service account"
	ServiceAccountHelp        = "Login name (UPN) or DN of the delegated account"
	ServicePassword           = "Password of the service account"
	LoginPattern              = "Pattern for login names"
	LoginPatternHelp          = "Placeholders: {firstname}, {lastname}, {initial} for the first letter"
	MailDomain                = "Domain for login name and email"
	MailDomainHelp            = "The part after the @, e.g. surrwerk.local"
	ReminderDays              = "Reminder to the supervisor"
	ReminderDaysHelp          = "Working days before the start date"
	BadgeFrom                 = "Badge time window from"
	BadgeTo                   = "Badge time window until"
	CollectFrom               = "Offboarding: collect badge from"
	LastDayTimeHelp           = "Time on the last working day"
	LockFrom                  = "Offboarding: lock account from"
	SMTPOn                    = "Send emails"
	SMTPOnHelp                = "Off: messages stay stored in the outbox."
	SMTPServer                = "SMTP server"
	SMTPUserHelp              = "Empty: without sign-in"
	Sender                    = "Sender"
	ReminderTemplate          = "Template: reminder to the supervisor"
	TemplateHelp              = "Placeholders: {name}, {start}, {case}, {supervisor}"
	ReminderDefault           = "Hello {supervisor}\n\nNo role profile has been chosen yet for {name} (start date {start}).\nPlease complete the ticket in case {case}.\n\nOnboarding platform"
	StatusTemplate            = "Template: status to everyone involved"
	StatusDefault             = "Hello\n\n{name} starts on {start}. Account, badge and devices are ready.\nCase: {case}\n\nOnboarding platform"
	APIOn                     = "REST API switched on"
	APIAllowed                = "Additional allowed addresses"
	APIAllowedHelp            = "One IP address or network per line, e.g. 192.168.1.0/24. The server itself is always allowed."
	APIHosts                  = "Additional host names of the server"
	APIHostsHelp              = "One name per line under which callers address the server. localhost and the computer name are always allowed."
	ADLoginOn                 = "Sign-in with the AD password"
	ADLoginOnHelp             = "Adds “Domain account” to the sign-in page. Needs an LDAPS connection."
	GroupRoles                = "AD groups to roles"
	GroupRolesHelp            = "One mapping per line: group name=role, e.g. GG_IT=it. People without a mapped group get no account by themselves."
	DueOnboardingHelp         = "Working days relative to the start date"
	DueOffboardingHelp        = "Working days relative to the last working day"
	DuePrefix                 = "Due: "
	WindowOrder               = "Badge time window: The end must be after the start"
	SMTPNeedsServer           = "SMTP server: Emails cannot be sent without a server"
	RequiredWithoutSimulation = "%s: required as soon as simulation mode is off"
	WholeNumber               = "Please enter a whole number"
	PortRange                 = "The port must be between 1 and 65535"
	DaysRange                 = "The number of days is outside the allowed range"
	TimeFormat                = "Please enter a time such as 07:00"
	PatternNeedsName          = "The pattern needs {firstname} or {lastname}"
	DomainInvalid             = "This is not a valid domain"
	NetworkInvalid            = "%q is neither an IP address nor a network"
	HostInvalid               = "%q: Please enter only the name, without a port and without http://"
	GroupRoleInvalid          = "%q: Please enter group name=role with an existing role"
)

// Texts of internal/tickets/actions.go.
const (
	TicketClosed         = "The ticket %s is already closed"
	TicketUnknown        = "The ticket %s does not exist"
	TicketOtherTeam      = "The ticket %s belongs to another team"
	StepRunning          = "The step is being carried out automatically right now"
	LogTicketDone        = "Ticket %s completed: %s"
	TicketNotTakeable    = "The ticket %s cannot be taken"
	LogTicketTaken       = "Ticket %s taken"
	TicketUnassigned     = "The ticket %s is not assigned to anybody"
	OnlyAssignee         = "Only the assigned person can release the ticket"
	LogTicketReleased    = "Ticket %s released again"
	CommentLength        = "Please enter a comment of at most 2000 characters"
	PasswordAlreadyShown = "The initial password has already been shown. If necessary, set a new one in Active Directory."
	LogPasswordShown     = "Initial password shown once"
	TimerNotWaiting      = "This timer is not waiting any more"
	LogTimerEarly        = "Timer “%s” triggered early (demo function)"
	OnlyAdministrators   = "This function is reserved for administrators"
	CaseUnknown          = "The case %s does not exist"
	CancelReasonMissing  = "Please give a reason for cancelling"
	CancelStepRunning    = "An automatic step is running right now. Please try again in a few seconds."
	LogCaseCancelled     = "Case cancelled. Reason: %s"
	LogCleanUp           = "Clean up by hand: %s"
	CleanAccountDisabled = "The AD account "
	CleanAccountGroups   = " is disabled. Former groups: "
	CleanAccount         = "Disable the AD account "
	CleanAccountEnd      = " and remove all its groups"
	CleanBadge           = "Delete and collect the badge"
	CleanWorkplace       = "Release the coffee credit and the workplace "
	CleanERP             = "Close the salary and expense account in the ERP"
	CleanDevices         = "Take back issued devices and update the inventory"
)

// Texts of internal/tickets/behaviour.go.
const (
	LogTicketCreated   = "Ticket %s created for %s: %s"
	LogNumbers         = "Personnel number %s and process number %s assigned"
	LogDossier         = "Onboarding file created. Responsible: %s (supervisor), IT, Facility services, Finance"
	LogOrder           = "Order B-%s to the supplier: %s. Recorded as sent."
	LogNoMessage       = "Step completed. No message is sent to the new person."
	LogTasksAssigned   = "Offboarding tasks assigned to Finance, Facility services and IT"
	LogIBANPresent     = "IBAN is available"
	LogCaseDone        = "Case completed"
	ReminderSubject    = "Reminder: role profile for "
	LogReminder        = "Reminder to %s, HR in copy"
	StatusSubject      = "Status: "
	StatusSubjectStart = " starts on "
	LogStatus          = "Status to the internal people involved: %s"
	LogAudit           = "Audit record created"
)

// Texts of internal/tickets/fields.go.
const (
	PersonRule      = "Please use only letters, spaces, hyphens, apostrophes and dots"
	TextRule        = "Please enter a meaningful text"
	SerialRule      = "Please use only letters, digits and hyphens, with at least one digit"
	SerialHelp      = "Printed on the device, e.g. PF-4K7X21"
	TooShort        = "%s: Please enter at least %d characters"
	TooLong         = "%s: Please enter at most %d characters"
	DateFormat      = ": Please enter a date in the format YYYY-MM-DD"
	DateTooEarly    = ": The date must not be before "
	DateTooLate     = ": The date must not be after "
	PleaseFillIn    = ": Please fill in"
	PleaseConfirm   = ": Please confirm"
	TextTooLong     = ": The text is too long"
	NumberRange     = ": Please enter a whole number from 1 to "
	UnknownEnd      = "” is unknown"
	FieldStart      = "The field “"
	FirstName       = "First name"
	LastName        = "Last name"
	StartDate       = "Start date"
	JobFunction     = "Function"
	Supervisor      = "Supervisor"
	WorkloadPercent = "Workload in per cent"
	SalaryIBAN      = "IBAN of the salary account"
	SalaryIBANHelp  = "Optional. If it is missing, Finance receives a ticket."
	ExitDate        = "Exit date"
	ExitDateHelp    = "End of the employment contract"
)

// Texts of internal/process/offboarding.go.
const (
	LastWorkDay = "Last working day"
)

// Texts of internal/tickets/fields.go.
const (
	LastWorkDayHelp = "Can be before the exit date because of holidays or release from work"
)

// Texts of internal/tickets/service.go.
const (
	TrainingMissing = "Without the confirmed high-voltage training (T_HV), no access to the workshop or to high voltage is granted"
	Unknown         = "Unknown"
	ViaAPI          = " (via API, not verified)"
	CaseClosed      = "The case %s is already closed"
)

// Texts of internal/tickets/start.go.
const (
	InvalidIBAN          = "Invalid IBAN – please check"
	OnlyHROnboarding     = "Only HR can start an onboarding"
	MasterDataIncomplete = "Master data incomplete, HR receives a ticket. "
	OnlyHROffboarding    = "Only HR can start an offboarding"
	PersonnelNumber      = "Personnel number"
	LoginName            = "Login name"
	DatesIncomplete      = "Exit date or last working day is missing, HR receives a ticket"
	LogCaseStarted       = "Case %s started"
	OnboardingExists     = "The case %[2]s with this start date is already running for %[1]s"
	PersonNeeded         = "Please give the personnel number or the login name"
	PersonUnknown        = "“%s” is unknown"
	CaseExists           = "The case %[2]s is already running for %[1]s"
	NotEmployed          = "%s is no longer employed"
)

// Texts of internal/tickets/tasks.go.
const (
	DoMasterData           = "Enter all master data completely. It is entered only here and passed on to all further steps."
	DoRoleProfile          = "Choose the role profile. It determines rights, software and access."
	ProfileOnlyDevelopment = " (Development only, with high-voltage training)"
	OnboardingBuddy        = "Onboarding buddy"
	DoBuddy                = "Choose who welcomes and introduces the new person on the first working day."
	DoNDA                  = "Have the non-disclosure agreement signed and enter the date of the signature."
	SignedOn               = "Signed on"
	DoTraining             = "Carry out the high-voltage safety training. Without this confirmation there is no access to the high-voltage area."
	TrainedOn              = "Training carried out on"
	TrainedBy              = "Carried out by"
	DoBadge                = "Program the badge on the badge computer with exactly this access. The computer has no network, so copy the information by hand."
	BadgeDone              = "The badge is programmed with the access listed here"
	DoCoffee               = "Activate the coffee credit and assign a workplace."
	Workplace              = "Workplace"
	WorkplaceHelp          = "e.g. 2nd floor, desk 14"
	CoffeeDone             = "The coffee credit is active"
	DoBudget               = "Approve the budget for the missing devices. The order then follows automatically."
	AmountCHF              = "Amount in CHF"
	ToOrder                = "To order"
	DoDelivery             = "The order is on its way. Record the delivery as soon as the devices have arrived. They are added to the inventory and reserved for this person."
	DoSetUp                = "Set up the devices and install the software."
	SetUpDone              = "Laptop and mobile phone are set up"
	DoCostCentre           = "Assign the cost centre."
	DoIBAN                 = "The IBAN is missing or has failed the check. Clarify the number and enter it here. It is then checked again."
	LogIBANEntered         = "IBAN entered: %s"
	DoAccounts             = "Open the salary and expense account in the ERP. The ERP is not connected, so confirm here that they are open."
	AccountsDone           = "Salary and expense account are open"
	DoPersonalise          = "Personalise the devices with the AD account and prepare them for handover."
	PersonaliseDone        = "The devices are personalised and ready for handover"
	DoWelcome              = "Welcome the new person and introduce them to the company."
	WelcomeDone            = "Welcome and introduction are done"
	DoExitDates            = "Enter the exit date and the last working day."
	DoSettlement           = "Prepare the final settlement and close the expense account."
	SettlementDone         = "The final settlement is prepared, the expense account is closed"
	DoBadgeExpiry          = "Set the expiry date of the badge to the last working day on the badge computer."
	BadgeExpiryDone        = "The expiry date is set"
	DoCollect              = "Collect the badge and release the coffee credit and the workplace."
	CollectDone            = "The badge is collected, the coffee credit and the workplace are released"
	DoTakeBack             = "Take back the devices listed here. They then return to the inventory."
	TakeBackDone           = "All listed devices have been returned"
	LogMasterData          = "Master data entered completely"
	LogIBANFailed          = "IBAN check failed (%s): %s"
	LogIBANPassed          = "IBAN check passed (%s)"
	ProfileNotAllowed      = "The role profile “%s” contains access to the workshop or to high voltage. It is only possible for people who join Development, because only there the high-voltage training takes place."
	LogProfile             = "Role profile “%s” chosen"
	LastDayAfterExit       = "The last working day must not be after the exit date"
	LastDayBeforeStart     = "The last working day must not be before the start date %s"
	LogExit                = "Exit on %s, last working day on %s"
	AccessLocked           = "Locked: no confirmed high-voltage training"
	LocationAccess         = "Access to location"
	Workshop               = "Workshop"
	HighVoltageArea        = "High-voltage area"
	ChargingStation        = "Charging station"
	ProfileOpen            = "Still open: the role profile has not been chosen yet"
	SimulatedMailbox       = "Email (simulated mailbox)"
	None                   = "None"
	DeviceWithSerial       = "%s, serial number %s"
	NoDevices              = "No devices recorded"
	LogNoStock             = "%s: none in stock"
	LogReserved            = "%s reserved: %s, serial number %s"
	LogDeviceState         = "%s %s, serial number %s: new status “%s”"
	ModelSuffix            = ": model"
	SerialSuffix           = ": serial number"
	SerialExists           = "The serial number %s is already in the inventory"
	LogDelivered           = "%s delivered and reserved: %s, serial number %s"
)

// Texts of internal/tickets/views.go.
const (
	FinanceClarifies = "Finance clarifies and enters the IBAN of the salary account here."
	DoRetry          = "This automatic step has failed. Remove the cause and start it again."
	ExitLabel        = "Exit date"
	EntryLabel       = "Start date"
	Workload         = "Workload"
	Employee         = "Employee"
)

// Texts of internal/tickets/worker.go.
const (
	LogTimer          = "Timer reached: %s"
	Simulated         = " (simulated)"
	LogAccountCreated = "AD account %s created and enabled%s. Mailbox %s only simulated (attribute mail)."
	LogGroupsGranted  = "Groups of the role profile “%s” granted%s: %s"
	CheckAfterLock    = "Check after locking: %w"
	LockNotConfirmed  = "The check does not confirm the lock: account enabled: %t, remaining groups: %s"
	LogAccountLocked  = "Account %s disabled, groups removed%s: %s. State read back and confirmed."
	LogStepFailed     = "Automatic step failed (attempt %d): %s"
	LogRetry          = "New attempt started"
)

// Texts of internal/web/admin.go.
const (
	People               = "People"
	ADLogin              = "Sign-in through AD"
	MasterData           = "Master data"
	Workflow             = "Workflow"
	Process              = "Process"
	Notifications        = "Notifications"
	Outbox               = "Outbox"
	DirectorySearch      = "Search in AD"
	AuditLog             = "Log"
	AdminOnly            = "The administration is only open to administrators"
	SectionUnknown       = "This section does not exist"
	SimulationHelp       = "In simulation mode, Active Directory stays unchanged."
	ProcessHelp          = "Changes apply to new tickets and timers. A due date only affects display and order."
	MailHelp             = "Notifications only go to internal users."
	APIHelp              = "The API has no sign-in. Anybody who calls it from an allowed address can work on all tickets."
	AccessHelp           = "Local accounts always work, even if Active Directory is not reachable. Domain passwords are checked by Active Directory and never stored here."
	SettingsSaved        = "The settings are saved."
	EntryUnknown         = "This entry does not exist"
	SavedEnd             = " saved."
	DeletedEnd           = " deleted."
	ConnectionTestFailed = "The connection test failed: "
	DirectorySearchHelp  = "Look up supervisors and groups. The search only reads and shows at most 50 results."
	TestSentTo           = "The test message was sent to "
	OutboxHelp           = "All internal messages. If sending is switched off, they stay stored here."
	MessageUnknown       = "This message does not exist"
	MessageSoon          = "The message will be sent shortly."
	DatabaseHelp         = "The connection is stored in the configuration file, not in the database. After saving, the service must be restarted."
	DemoNoDatabase       = "There is no database in demo mode"
	DatabaseSaved        = "Connection checked and saved. Please restart the service."
	DatabaseWorks        = "The connection works. Nothing was saved."
	DemoHelp             = "Tools for the presentation."
	SampleLoaded         = "The sample data is loaded."
	LogHelp              = "The newest 300 results."
)

// Texts of internal/web/api.go.
const (
	InternalError     = "An internal error has occurred. The server log contains the details."
	APIAddressRefused = "API calls are not allowed from this address. The administrators can allow further addresses."
	APIHostRefused    = "The host name of the request is not allowed. The administrators can allow further host names."
	DatabaseOffline   = "The database is not reachable"
	APIOff            = "The API is switched off"
	APIContentType    = "Please use the content type “application/json; charset=utf-8”"
	APITooLarge       = "The content is too large or incomplete"
	APINotUTF8        = "The content is not encoded in UTF-8. In PowerShell, -ContentType 'application/json; charset=utf-8' helps."
	APINotJSON        = "The content is not a valid JSON object"
	APIMoreContent    = "There is more content after the JSON object"
	APIValueKind      = "” must be a text, a number or true/false"
	APIActorLength    = "actor: Please give a name of at most 80 characters"
	APITypes          = "type: Possible values are "
	APICaseStatuses   = "status: Possible values are running, done and cancelled"
	APITicketStatuses = "status: Possible values are all, open, in_progress, done, failed and cancelled"
	APIFieldsObject   = "fields: Please give an object with the fields of the ticket"
	APIFieldMisplaced = "” is unknown here. The fields of the ticket belong into “fields”."
)

// Texts of internal/web/apidocs.go.
const (
	RESTAPI = "REST API"
)

// Texts of internal/web/inbox.go.
const (
	NoDueDate      = "No due date"
	Today          = "today"
	Tomorrow       = "tomorrow"
	DaysAgo        = "%d days ago"
	Yesterday      = "yesterday"
	InDays         = "in %d days"
	Later          = "Later"
	Closed         = "Closed"
	Overdue        = "Overdue"
	WithoutDueDate = "No due date"
	NextDays       = "Within the next 7 days"
	NextWeeks      = "Within the next 3 weeks"
	RecentlyDone   = "Recently done"
	MyTickets      = "My tickets"
)

// Texts of internal/web/pages.go.
const (
	FormUnreadable      = "The form could not be read"
	StepRetried         = "The step is carried out again. Reload the page in a few seconds."
	Ticket              = "Ticket "
	TicketDoneEnd       = " is done."
	TicketTaken         = "You have taken the ticket."
	TicketReleased      = "The ticket is open to the whole team again."
	CommentSaved        = "The comment is saved."
	Cases               = "Cases"
	NoAuditYet          = "There is no audit record for this case yet"
	AuditRecord         = "Audit record "
	CaseCancelledNotice = "The case is cancelled. Check the history for what must be cleaned up by hand."
	TimerUnknown        = "This timer does not exist"
	TimerTriggered      = "The timer is triggered."
	OnlyHRStarts        = "Only HR can start cases"
	StartOnboarding     = "Start onboarding"
	OnboardingIntro     = "Enter the master data once. All teams then receive their tickets automatically."
	StartOffboarding    = "Start offboarding"
	OffboardingIntro    = "Choose the person and enter both dates. The account and its rights are removed automatically on the last working day."
	NewOnboarding       = "New onboarding"
	NewOffboarding      = "New offboarding"
	CaseWord            = "Case "
	StartedEnd          = " is started."
	Attention           = " Please note: "
)

// Texts of internal/web/render.go.
const (
	InternalErrorShort = "An internal error has occurred."
)

// Texts of internal/web/server.go.
const (
	EndpointUnknown = "This endpoint does not exist, or it does not support this method"
	PageUnknown     = "This page does not exist"
	Error           = "Error"
)

// Texts of internal/web/session.go.
const (
	SignIn = "Sign in"
)
