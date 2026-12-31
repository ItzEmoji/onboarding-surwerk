# Reads and clicks the pages of a running MSI, and takes a picture of each one. Only for the tests in GitHub Actions.

Add-Type -ReferencedAssemblies System.Drawing @'
using System;
using System.Collections.Generic;
using System.Drawing;
using System.Runtime.InteropServices;
using System.Text;

public static class MsiWindow
{
    private delegate bool Found(IntPtr window, IntPtr unused);
    [DllImport("user32.dll")] private static extern bool EnumWindows(Found found, IntPtr unused);
    [DllImport("user32.dll")] private static extern bool EnumChildWindows(IntPtr parent, Found found, IntPtr unused);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] private static extern int GetClassName(IntPtr window, StringBuilder text, int length);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] private static extern IntPtr SendMessage(IntPtr window, int message, IntPtr length, StringBuilder text);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] private static extern IntPtr SendMessage(IntPtr window, int message, IntPtr first, IntPtr second);
    [DllImport("user32.dll")] private static extern bool PostMessage(IntPtr window, int message, IntPtr first, IntPtr second);
    [DllImport("user32.dll")] private static extern bool IsWindowVisible(IntPtr window);
    [DllImport("user32.dll")] public static extern bool IsWindowEnabled(IntPtr window);
    [DllImport("user32.dll")] private static extern bool SetForegroundWindow(IntPtr window);
    [DllImport("user32.dll")] private static extern bool PrintWindow(IntPtr window, IntPtr target, int flags);
    [DllImport("user32.dll")] private static extern bool GetWindowRect(IntPtr window, out Area area);
    private struct Area { public int Left, Top, Right, Bottom; }

    public static string Class(IntPtr window) { var text = new StringBuilder(200); GetClassName(window, text, 200); return text.ToString(); }
    public static string Text(IntPtr window) { var text = new StringBuilder(4000); SendMessage(window, 0x000D, (IntPtr)4000, text); return text.ToString(); }
    // Types like a person. Windows Installer does not notice a text that is only set.
    public static void Write(IntPtr window, string text)
    {
        SendMessage(window, 0x0007, IntPtr.Zero, IntPtr.Zero);
        SendMessage(window, 0x00B1, IntPtr.Zero, (IntPtr)(-1));
        foreach (char letter in text) SendMessage(window, 0x0102, (IntPtr)letter, IntPtr.Zero);
        SendMessage(window, 0x0008, IntPtr.Zero, IntPtr.Zero);
    }
    public static bool Checked(IntPtr window) { return SendMessage(window, 0x00F0, IntPtr.Zero, IntPtr.Zero) == (IntPtr)1; }
    public static void Click(IntPtr dialog, IntPtr button) { SetForegroundWindow(dialog); PostMessage(button, 0x00F5, IntPtr.Zero, IntPtr.Zero); }

    public static IntPtr[] Dialogs()
    {
        var list = new List<IntPtr>();
        EnumWindows((window, unused) => { string name = Class(window); if (IsWindowVisible(window) && (name.StartsWith("MsiDialog") || name == "#32770")) list.Add(window); return true; }, IntPtr.Zero);
        return list.ToArray();
    }
    // Visible console windows, of the classic console or of Windows Terminal.
    public static IntPtr[] Consoles()
    {
        var list = new List<IntPtr>();
        EnumWindows((window, unused) => { string name = Class(window); if (IsWindowVisible(window) && (name == "ConsoleWindowClass" || name == "CASCADIA_HOSTING_WINDOW_CLASS")) list.Add(window); return true; }, IntPtr.Zero);
        return list.ToArray();
    }
    public static IntPtr[] Controls(IntPtr dialog)
    {
        var list = new List<IntPtr>();
        EnumChildWindows(dialog, (window, unused) => { if (IsWindowVisible(window)) list.Add(window); return true; }, IntPtr.Zero);
        return list.ToArray();
    }
    public static void Save(IntPtr dialog, string path)
    {
        Area area; GetWindowRect(dialog, out area);
        using (var picture = new Bitmap(Math.Max(1, area.Right - area.Left), Math.Max(1, area.Bottom - area.Top)))
        using (var canvas = Graphics.FromImage(picture))
        {
            IntPtr target = canvas.GetHdc();
            PrintWindow(dialog, target, 2);
            canvas.ReleaseHdc(target);
            picture.Save(path);
        }
    }
}
'@

$PictureFolder = Join-Path $env:RUNNER_TEMP 'pages'
$null = New-Item -ItemType Directory -Force $PictureFolder

function Get-PageText {
    $lines = foreach ($dialog in [MsiWindow]::Dialogs()) { [MsiWindow]::Text($dialog); foreach ($control in [MsiWindow]::Controls($dialog)) { [MsiWindow]::Text($control) } }
    $lines -join "`n"
}

# Returns the page that shows this text, and saves its picture.
function Wait-Page([string] $Text, [string] $Picture, [int] $Seconds = 60) {
    $end = (Get-Date).AddSeconds($Seconds)
    while ((Get-Date) -lt $end) {
        foreach ($dialog in [MsiWindow]::Dialogs()) {
            foreach ($control in [MsiWindow]::Controls($dialog)) {
                if ([MsiWindow]::Text($control) -like "*$Text*") {
                    Start-Sleep -Milliseconds 700 # the page is drawn piece by piece
                    if ($Picture) { [MsiWindow]::Save($dialog, "$PictureFolder\$Picture.png") }
                    return $dialog
                }
            }
        }
        Start-Sleep -Milliseconds 200
    }
    throw "There is no page with '$Text'. Visible: $(Get-PageText)"
}

function Get-Control($Page, [string] $Text) {
    foreach ($control in [MsiWindow]::Controls($Page)) { if ([MsiWindow]::Class($control) -match 'Button' -and [MsiWindow]::Text($control).Replace('&', '') -like $Text) { return $control } }
    throw "There is no '$Text' on this page: $(Get-PageText)"
}

function Push-Button($Page, [string] $Text) { [MsiWindow]::Click($Page, (Get-Control $Page $Text)); Start-Sleep -Milliseconds 700 }
function Test-Ticked($Page, [string] $Text) { [MsiWindow]::Checked((Get-Control $Page $Text)) }
function Test-Usable($Page, [string] $Text) { [MsiWindow]::IsWindowEnabled((Get-Control $Page $Text)) }

function Write-Field($Page, [string] $Text) {
    $field = [MsiWindow]::Controls($Page) | Where-Object { [MsiWindow]::Class($_) -match 'Edit' } | Select-Object -First 1
    if (-not $field) { throw 'There is no field on this page.' }
    [MsiWindow]::Write($field, $Text)
}

# Exactly what Windows does when somebody clicks "Uninstall" in "Installed apps".
function Start-Uninstall([string] $Log) {
    $entry = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\SurrwerkTickets'
    $program, $arguments = $entry.UninstallString -split ' ', 2
    if ($Log) { $arguments += " /l*v `"$Log`"" }
    Start-Process $program -ArgumentList $arguments -PassThru
}
