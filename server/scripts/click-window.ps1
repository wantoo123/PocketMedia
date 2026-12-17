param(
  [string]$ProcessName = "PocketMedia-dev",
  [int]$X = 0,
  [int]$Y = 0,
  [int]$Scroll = 0,
  [string]$OutFile = ""
)

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class Win32Click {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int X, int Y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint dwFlags, uint dx, uint dy, uint dwData, UIntPtr dwExtraInfo);
  [StructLayout(LayoutKind.Sequential)]
  public struct RECT { public int Left; public int Top; public int Right; public int Bottom; }
}
"@
[Win32Click]::SetProcessDPIAware() | Out-Null

$proc = Get-Process -Name $ProcessName -ErrorAction Stop | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
if (-not $proc) { throw "no window for $ProcessName" }
$h = $proc.MainWindowHandle
[Win32Click]::ShowWindow($h, 9) | Out-Null
[Win32Click]::SetForegroundWindow($h) | Out-Null
Start-Sleep -Milliseconds 300
$rect = New-Object Win32Click+RECT
[Win32Click]::GetWindowRect($h, [ref]$rect) | Out-Null
$sx = $rect.Left + $X
$sy = $rect.Top + $Y
[Win32Click]::SetCursorPos($sx, $sy) | Out-Null
Start-Sleep -Milliseconds 120
if ($Scroll -ne 0) {
  $wheel = if ($Scroll -lt 0) { [uint32](4294967296 + [int64]$Scroll) } else { [uint32]$Scroll }
  [Win32Click]::mouse_event(0x0800, 0, 0, $wheel, [UIntPtr]::Zero)
  Start-Sleep -Milliseconds 400
} else {
  [Win32Click]::mouse_event(0x0002, 0, 0, 0, [UIntPtr]::Zero)
  Start-Sleep -Milliseconds 60
  [Win32Click]::mouse_event(0x0004, 0, 0, 0, [UIntPtr]::Zero)
  Start-Sleep -Milliseconds 500
}

if ($OutFile) {
  $outPath = [System.IO.Path]::GetFullPath((Join-Path (Get-Location).Path $OutFile))
  $dir = Split-Path -Parent $outPath
  if ($dir -and -not (Test-Path $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
  $w = $rect.Right - $rect.Left
  $hh = $rect.Bottom - $rect.Top
  $bmp = New-Object System.Drawing.Bitmap $w, $hh
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen($rect.Left, $rect.Top, 0, 0, $bmp.Size)
  $bmp.Save($outPath, [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose()
  $bmp.Dispose()
  Write-Output "clicked ($X,$Y), saved $outPath"
} else {
  Write-Output "clicked ($X,$Y)"
}
