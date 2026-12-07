# Regenerate the checked-in PE resources with Go and PowerShell 7.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$dir = Join-Path $PSScriptRoot '../kubai-studio'
$images = foreach ($size in 16,20,24,32,40,48,64,128,256,1024) {
    $bmp = [Drawing.Bitmap]::new($size,$size)
    $g = [Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = 'AntiAlias'
    $g.ScaleTransform($size/64,$size/64)
    # 64-unit master. Keep the dome anchored to the bottom left.
    $panel = [Drawing.Drawing2D.GraphicsPath]::new()
    $panel.AddArc(0,0,20,20,180,90)
    $panel.AddArc(44,0,20,20,270,90)
    $panel.AddArc(44,44,20,20,0,90)
    $panel.AddArc(0,44,20,20,90,90)
    $panel.CloseFigure()
    $paper = [Drawing.Drawing2D.LinearGradientBrush]::new([Drawing.Point]::new(0,0),[Drawing.Point]::new(44,64),[Drawing.Color]::White,[Drawing.Color]::FromArgb(235,235,237))
    $g.FillPath($paper,$panel)
    $paper.Dispose()
    $white = [Drawing.Brushes]::White
    $black = [Drawing.Brushes]::Black
    $face = [Drawing.Drawing2D.GraphicsPath]::new()
    # Visible black area grows from 23.7% to roughly 27.3% of the tile.
    $face.AddArc([single]-9.75,[single]33.35,[single]61.3,[single]61.3,[single]227.01,[single]132.99)
    $face.AddArc(0,44,20,20,90,90)
    $face.CloseFigure()
    $g.FillPath($black,$face)
    $face.Dispose()
    $g.TranslateTransform(-0.7,0.65)
    foreach ($x in 16,28.4) {
        $g.FillEllipse($white,[single]($x-5.45),[single]39.55,[single]10.9,[single]10.9)
        $g.FillEllipse($black,[single]($x+0.45),[single]40.35,[single]3.65,[single]3.65)
    }
    $light = [Drawing.Pen]::new([Drawing.Color]::White,[single][Math]::Max(0.52,32/$size))
    $light.StartCap = $light.EndCap = 'Round'
    $g.DrawArc($light,21.3,37.9,14.2,14.2,221,272)
    $g.FillEllipse($white,33.8,37.9,1.5,1.5)
    $light.Dispose()
    if ($size -eq 1024) {
        $bmp.Save((Join-Path $dir 'mimo-1024.png'),[Drawing.Imaging.ImageFormat]::Png)
        $panel.Dispose()
        $g.Dispose()
        $bmp.Dispose()
        continue
    }
    if ($size -eq 256) {$bmp.Save((Join-Path $dir 'mimo.png'),[Drawing.Imaging.ImageFormat]::Png)}
    $stream = [IO.MemoryStream]::new()
    $bmp.Save($stream,[Drawing.Imaging.ImageFormat]::Png)
    [pscustomobject]@{Size=$size;Data=$stream.ToArray()}
    $panel.Dispose()
    $g.Dispose()
    $bmp.Dispose()
    $stream.Dispose()
}
$ico = Join-Path $dir 'app.ico'
$writer = [IO.BinaryWriter]::new([IO.File]::Create($ico))
try {
    $writer.Write([uint16]0)
    $writer.Write([uint16]1)
    $writer.Write([uint16]$images.Count)
    $offset = 6 + 16*$images.Count
    foreach ($img in $images) {
        $writer.Write([byte]($img.Size%256))
        $writer.Write([byte]($img.Size%256))
        $writer.Write([uint16]0)
        $writer.Write([uint16]1)
        $writer.Write([uint16]32)
        $writer.Write([int]$img.Data.Length)
        $writer.Write([int]$offset)
        $offset += $img.Data.Length
    }
    foreach ($img in $images) {$writer.Write([byte[]]$img.Data)}
} finally {$writer.Dispose()}
go run github.com/akavel/rsrc@v0.10.2 -ico $ico -o "$dir/app_windows_amd64.syso"
if ($LASTEXITCODE) {throw 'resource build failed'}
