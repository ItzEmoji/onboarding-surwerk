using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Text;
using Microsoft.Win32;
using WixToolset.Dtf.WindowsInstaller;

namespace SurrwerkTickets
{
    /// <summary>
    /// Connects the pages of the MSI with install.ps1. Nothing here deletes anything: the choice goes to the script,
    /// and its progress and result come back as lines that start with "@".
    /// </summary>
    public static class Actions
    {
        // Written by install.ps1, because the pages run without administrator rights and cannot read the data folder.
        private const string InfoKey = @"SOFTWARE\SurrwerkTickets";

        // How the elevated part tells the last page what has happened. Windows forgets this key at the next restart.
        private const string ResultKey = @"SOFTWARE\SurrwerkTicketsUninstall";

        /// <summary>One line on the first page.</summary>
        private sealed class Component
        {
            public Component(string name, string property, string text, bool selected)
            {
                Name = name;
                Property = property;
                Text = text;
                Selected = selected;
            }

            public string Name { get; }
            public string Property { get; }
            public string Text { get; }
            public bool Selected { get; }
        }

        // The names are those of Get-Components in installer/modules/Uninstall.ps1. A test compares them.
        private static readonly Component[] Components =
        {
            new Component("Firewall", "REMOVE_FIREWALL", "Firewall rule", true),
            new Component("Database", "REMOVE_DATABASE", "Database and its user", true),
            new Component("Configuration", "REMOVE_CONFIG", "Configuration files", true),
            new Component("Files", "REMOVE_FILES", "Own language files", true),
            new Component("Logs", "REMOVE_LOGS", "Logs", true),
            new Component("MySql", "REMOVE_MYSQL", "MySQL Server and its data folder", false),
            new Component("Backups", "REMOVE_BACKUPS", "Earlier backups", false),
            new Component("Certificates", "REMOVE_CERTIFICATES", "Certificates", false),
            new Component("Directory", "REMOVE_DIRECTORY", "Service account, groups and OU in Active Directory", false),
        };

        // --- Pages ---------------------------------------------------------------------------------------------------

        /// <summary>Fills the first page: what exists here, and what is selected at first.</summary>
        [CustomAction]
        public static ActionResult LoadChoices(Session session)
        {
            using (RegistryKey info = OpenMachine().OpenSubKey(InfoKey))
            {
                foreach (Component component in Components)
                {
                    // Without this entry nobody knows, so the component is shown. The script skips what does not exist.
                    bool exists = info?.GetValue(component.Name) as string != "no";
                    session["HAS_" + component.Property] = exists ? "1" : "";
                    session[component.Property] = exists && component.Selected ? "1" : "";
                }
                session["DATABASENAME"] = info?.GetValue("DatabaseName") as string ?? "";
                session["NEEDPASSWORD"] = info?.GetValue("AdminAccess") as string == "no" ? "1" : "";
            }
            session["DATABASELABEL"] = DatabaseText(session["DATABASENAME"]);
            session["CREATE_BACKUP"] = "1";
            if (session["BACKUP_PATH"].Length == 0)
            {
                session["BACKUP_PATH"] = Path.Combine(ProgramData(), "SurrwerkTickets-backup");
            }
            session["CHOSENONPAGE"] = "1";
            return ActionResult.Success;
        }

        /// <summary>Checks the first page and writes the texts of the second one.</summary>
        [CustomAction]
        public static ActionResult CheckChoices(Session session)
        {
            session["CHOICEPROBLEM"] = "";
            bool database = IsSet(session, "REMOVE_DATABASE");
            if (database && IsSet(session, "CREATE_BACKUP"))
            {
                session["CHOICEPROBLEM"] = BackupProblem(session["BACKUP_PATH"], session["INSTALLFOLDER"]);
            }
            var remove = new List<string> { "Program and Windows service" };
            var keep = new List<string>();
            foreach (Component component in Components.Where(component => IsSet(session, "HAS_" + component.Property)))
            {
                string text = component.Name == "Database" ? session["DATABASELABEL"] : component.Text;
                bool chosen = IsSet(session, component.Property) && (component.Name != "MySql" || database);
                (chosen ? remove : keep).Add(text);
            }
            session["REMOVELIST"] = string.Join("\r\n", remove);
            session["KEEPLIST"] = keep.Count > 0 ? string.Join("\r\n", keep) : "Nothing";
            session["BACKUPTEXT"] = !database ? "" : IsSet(session, "CREATE_BACKUP")
                ? "Before that, the database is saved in " + session["BACKUP_PATH"]
                : "There is no backup of the database.";
            return ActionResult.Success;
        }

        private static string DatabaseText(string name) => name.Length > 0 ? "Database " + name + " and its user" : "Database and its user";

        private static string BackupProblem(string folder, string programFolder)
        {
            try
            {
                if (!Path.IsPathRooted(folder) || Path.GetFullPath(folder).TrimEnd('\\') != folder.TrimEnd('\\'))
                {
                    return "The folder for the backup needs a full path such as D:\\Backup.";
                }
            }
            catch (Exception problem) when (problem is ArgumentException || problem is NotSupportedException || problem is PathTooLongException)
            {
                return "This is not possible as a folder: " + folder;
            }
            foreach (string removed in new[] { Path.Combine(ProgramData(), "SurrwerkTickets"), Path.Combine(ProgramData(), "MySQL"), programFolder })
            {
                if (removed.Length > 0 && (folder.TrimEnd('\\') + "\\").StartsWith(removed.TrimEnd('\\') + "\\", StringComparison.OrdinalIgnoreCase))
                {
                    return "The backup cannot be in " + removed + ", because this folder can be removed. Choose another one.";
                }
            }
            return "";
        }

        /// <summary>Reads the result for the last page.</summary>
        [CustomAction]
        public static ActionResult ReadResult(Session session)
        {
            using (RegistryKey result = OpenMachine().OpenSubKey(ResultKey))
            {
                session["RESULTREMOVED"] = result?.GetValue("Removed") as string ?? "The program and its service";
                session["RESULTKEPT"] = result?.GetValue("Kept") as string ?? "Nothing";
                session["RESULTFAILED"] = result?.GetValue("Failed") as string ?? "";
                session["CONTINUEWITH"] = result?.GetValue("ContinueWith") as string ?? "";
                session["CONTINUEFOLDER"] = result?.GetValue("ContinueFolder") as string ?? "";
                session["CONTINUEDATABASE"] = result?.GetValue("Database") as string ?? "";
            }
            session["CONTINUENOW"] = "1";
            return ActionResult.Success;
        }

        /// <summary>
        /// Opens a visible PowerShell window that goes on with the same choice: after a failure with the installed scripts,
        /// after success with the copy that the elevated part has made. Windows asks for administrator rights again.
        /// </summary>
        [CustomAction]
        public static ActionResult ContinueInPowerShell(Session session)
        {
            string folder = session["CONTINUEFOLDER"];
            bool copy = folder.Length > 0;
            string script = Path.Combine(copy ? folder : session["INSTALLFOLDER"], "install.ps1");
            string database = copy ? session["CONTINUEDATABASE"] : session["DATABASENAME"];
            string names = copy ? session["CONTINUEWITH"] : string.Join(",", ChosenNames(session));
            bool data = names.Split(',').Contains("Database");

            var arguments = new StringBuilder("-NoProfile -ExecutionPolicy RemoteSigned -File " + Quote(script) + " -Action Uninstall -KeepOpen");
            arguments.Append(" -Remove " + Quote(names));
            if (data)
            {
                // Without a name here, the window asks for it.
                if (database.Length > 0) { arguments.Append(" -ConfirmDatabaseName " + Quote(database)); }
                arguments.Append(IsSet(session, "CREATE_BACKUP") ? " -BackupPath " + Quote(session["BACKUP_PATH"].TrimEnd('\\')) : " -SkipBackup");
            }
            try
            {
                Process.Start(new ProcessStartInfo(PowerShell(), arguments.ToString()) { UseShellExecute = true, Verb = "runas" })?.Dispose();
            }
            catch (System.ComponentModel.Win32Exception problem)
            {
                session.Log("PowerShell was not started: " + problem.Message); // for example, somebody has said no to Windows
            }
            return ActionResult.Success;
        }

        // --- Removal -------------------------------------------------------------------------------------------------

        /// <summary>Passes the choice on to RemoveData, which cannot read properties itself.</summary>
        [CustomAction]
        public static ActionResult PrepareRemoval(Session session)
        {
            bool page = IsSet(session, "CHOSENONPAGE");
            var data = new CustomActionData
            {
                ["Folder"] = session["INSTALLFOLDER"],
                ["Remove"] = string.Join(",", ChosenNames(session)),
                ["Window"] = page ? "yes" : "no",
                ["Database"] = session["DATABASENAME"],
                ["Backup"] = (page ? IsSet(session, "CREATE_BACKUP") : !IsSet(session, "SKIP_BACKUP")) ? "yes" : "no",
                ["BackupPath"] = session["BACKUP_PATH"],
                ["Password"] = session["MYSQLROOTPASSWORD"],
            };
            session["RemoveData"] = data.ToString();
            return ActionResult.Success;
        }

        /// <summary>
        /// Runs with administrator rights after the service has stopped and before the files are removed. If the script
        /// fails before it has deleted anything, a person can repeat, go on without deleting the database, or cancel.
        /// </summary>
        [CustomAction]
        public static ActionResult RemoveData(Session session)
        {
            CustomActionData wish = session.CustomActionData;
            var names = new List<string>(wish["Remove"].Split(new[] { ',' }, StringSplitOptions.RemoveEmptyEntries));
            while (true)
            {
                var result = new Dictionary<string, List<string>>();
                int code;
                try { code = RunScript(session, wish, names, result); }
                catch (Exception problem) when (problem is IOException || problem is System.ComponentModel.Win32Exception)
                {
                    code = 1;
                    Add(result, "problem", problem.Message);
                }
                if (code == 0)
                {
                    SaveResult(result);
                    return ActionResult.Success;
                }
                string reason = string.Join(" ", Get(result, "problem"));
                session.Log("install.ps1 ended with " + code + ": " + Escape(reason));
                if (names.All(name => name == "Firewall" || name == "KeepFirewall"))
                {
                    return ActionResult.Success; // all data stays anyway, and only the firewall rule may be left
                }
                switch (Ask(session, reason, names.Contains("Database")))
                {
                    case MessageResult.Retry:
                        continue;
                    case MessageResult.Ignore:
                        names.RemoveAll(name => name == "Database" || name == "MySql");
                        continue;
                    default:
                        return ActionResult.Failure;
                }
            }
        }

        private static MessageResult Ask(Session session, string reason, bool database)
        {
            // The window of Windows Installer has room for about six lines.
            string text = "Nothing was deleted yet. " + reason + "\r\n\r\n"
                + (database ? "Ignore keeps the database and continues. " : "") + "Cancel keeps the program.";
            using (var record = new Record(0))
            {
                record.SetString(0, Escape(text));
                var buttons = database ? MessageButtons.AbortRetryIgnore : MessageButtons.RetryCancel;
                try { return session.Message(InstallMessage.User | (InstallMessage)(int)buttons | (InstallMessage)(int)MessageIcon.Warning, record); }
                catch (InstallCanceledException) { return MessageResult.Cancel; }
            }
        }

        private static int RunScript(Session session, CustomActionData wish, List<string> names, Dictionary<string, List<string>> result)
        {
            string script = Path.Combine(wish["Folder"], "install.ps1");
            var start = new ProcessStartInfo(PowerShell(), "-NoProfile -NonInteractive -ExecutionPolicy RemoteSigned -File " + Quote(script) + " -Action Uninstall -FromMsi")
            {
                UseShellExecute = false,
                CreateNoWindow = true, // its output appears on the progress page
                RedirectStandardInput = true,
                RedirectStandardOutput = true,
                StandardOutputEncoding = Encoding.UTF8,
                WorkingDirectory = Environment.SystemDirectory,
            };
            using (Process process = Process.Start(start))
            {
                // Everything goes through the standard input, because other people can read a command line.
                Send(process, "remove", string.Join(",", names));
                Send(process, "database", wish["Database"]);
                Send(process, "backup", wish["Backup"]);
                Send(process, "backupPath", wish["BackupPath"]);
                Send(process, "window", wish["Window"]);
                Send(process, "password", wish["Password"]);
                process.StandardInput.Close();
                string line;
                while ((line = process.StandardOutput.ReadLine()) != null)
                {
                    if (!line.StartsWith("@", StringComparison.Ordinal))
                    {
                        if (line.Trim().Length > 0) { session.Log("  " + Escape(line)); }
                        continue;
                    }
                    int space = line.IndexOf(' ');
                    if (space < 0) { continue; }
                    string kind = line.Substring(1, space - 1);
                    string text = line.Substring(space + 1);
                    if (kind == "step") { ShowStep(session, text); } else { Add(result, kind, text); }
                }
                process.WaitForExit();
                return process.ExitCode;
            }
        }

        private static void Send(Process process, string name, string value)
        {
            process.StandardInput.WriteLine(name + "=" + Convert.ToBase64String(Encoding.UTF8.GetBytes(value ?? "")));
        }

        private static void ShowStep(Session session, string text)
        {
            using (var record = new Record(3))
            {
                record.SetString(1, "RemoveData");
                record.SetString(2, text);
                record.SetString(3, "");
                try { session.Message(InstallMessage.ActionStart, record); }
                catch (InstallCanceledException) { } // half of a removal is worse than the whole one
            }
        }

        private static void SaveResult(Dictionary<string, List<string>> result)
        {
            using (RegistryKey machine = OpenMachine())
            {
                machine.DeleteSubKeyTree(ResultKey, false);
                using (RegistryKey key = machine.CreateSubKey(ResultKey, RegistryKeyPermissionCheck.ReadWriteSubTree, RegistryOptions.Volatile))
                {
                    key.SetValue("Removed", string.Join(", ", Get(result, "removed")));
                    List<string> kept = Get(result, "kept");
                    // The page has room for about eight lines and would run the last ones together.
                    key.SetValue("Kept", kept.Count > 0 ? string.Join(kept.Count > 5 ? "; " : "\r\n", kept) : "Nothing");
                    key.SetValue("Failed", string.Join("\r\n", Get(result, "failed")));
                    key.SetValue("ContinueWith", string.Join("", Get(result, "continueWith")));
                    key.SetValue("ContinueFolder", string.Join("", Get(result, "continue")));
                    key.SetValue("Database", string.Join("", Get(result, "database")));
                }
            }
        }

        // --- Helpers -------------------------------------------------------------------------------------------------

        /// <summary>The names for "-Remove". Without pages, the firewall rule goes too, because it is useless without the program.</summary>
        private static List<string> ChosenNames(Session session)
        {
            var names = Components.Where(component => IsSet(session, component.Property)).Select(component => component.Name).ToList();
            if (!names.Contains("Firewall")) { names.Add(IsSet(session, "CHOSENONPAGE") ? "KeepFirewall" : "Firewall"); }
            if (!names.Contains("Database")) { names.Remove("MySql"); }
            return names;
        }

        // Windows Installer would replace "[Name]" by a property.
        private static string Escape(string text) => text.Replace("[", "(").Replace("]", ")").Replace("{", "(").Replace("}", ")");

        private static bool IsSet(Session session, string property)
        {
            string value = session[property];
            return value.Length > 0 && value != "0";
        }

        private static void Add(Dictionary<string, List<string>> lines, string kind, string text)
        {
            if (!lines.TryGetValue(kind, out List<string> list)) { lines[kind] = list = new List<string>(); }
            list.Add(text);
        }

        private static List<string> Get(Dictionary<string, List<string>> lines, string kind)
        {
            return lines.TryGetValue(kind, out List<string> list) ? list : new List<string>();
        }

        private static RegistryKey OpenMachine() => RegistryKey.OpenBaseKey(RegistryHive.LocalMachine, RegistryView.Registry64);

        private static string ProgramData() => Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData);

        private static string PowerShell() => Path.Combine(Environment.SystemDirectory, @"WindowsPowerShell\v1.0\powershell.exe");

        // A path cannot contain a quotation mark, and a backslash at the end would escape ours.
        private static string Quote(string text) => "\"" + text.Replace("\"", "").TrimEnd('\\') + "\"";
    }
}
