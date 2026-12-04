param([int]$ProcessId, [int]$WaitMs = 8000)
# close-app.ps1: the Pung app's window closed as its X closes it (WM_CLOSE to its window of class
# PungApp), and whether the process then ended: "yes" or "no". Every top-level window the process
# shows is named first (class and title), so a window that stood in the way is seen.
# Used by windows/app-check.sh.
Add-Type @"
using System; using System.Text; using System.Runtime.InteropServices;
public class CloseApp {
  public delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc f, IntPtr l);
  [DllImport("user32.dll")] public static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  public static string Close(uint pid) {
    var said = new StringBuilder(); IntPtr app = IntPtr.Zero;
    EnumWindows((h, l) => { uint p; GetWindowThreadProcessId(h, out p);
      if (p == pid && IsWindowVisible(h)) {
        var c = new StringBuilder(64); GetClassName(h, c, 64); var t = new StringBuilder(128); GetWindowText(h, t, 128);
        said.Append(c + " '" + t + "'; ");
        if (c.ToString() == "PungApp") app = h;
      } return true; }, IntPtr.Zero);
    if (app != IntPtr.Zero) PostMessage(app, 0x0010, IntPtr.Zero, IntPtr.Zero);
    return said.ToString();
  }
}
"@
$p = Get-Process -Id $ProcessId -EA 0
if (-not $p) { "yes"; exit 0 }
[Console]::Error.WriteLine("windows: " + [CloseApp]::Close([uint32]$ProcessId))
if ($p.WaitForExit($WaitMs)) { "yes" } else { "no" }
