# SPDX-License-Identifier: GPL-3.0-only
# Render the local, noncommercial event notices with standard Windows fonts.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$output = Join-Path $PSScriptRoot '../.local/reference'
function New-FixtureEventCard([string] $Id, [string] $Kicker, [string] $Title, [string] $Line, [string] $Base, [string] $Tint, [string] $Figure) {
    $bitmap = [Drawing.Bitmap]::new(640, 280)
    $g = [Drawing.Graphics]::FromImage($bitmap)
    $g.SmoothingMode = 'AntiAlias'
    $g.TextRenderingHint = 'AntiAliasGridFit'
    $background = [Drawing.Drawing2D.LinearGradientBrush]::new(
        [Drawing.Rectangle]::new(0,0,640,280), [Drawing.ColorTranslator]::FromHtml($Base),
        [Drawing.ColorTranslator]::FromHtml($Tint), 15.0)
    $g.FillRectangle($background, 0,0,640,280)
    $glow = [Drawing.SolidBrush]::new([Drawing.Color]::FromArgb(27,255,255,255))
    $gold = [Drawing.SolidBrush]::new([Drawing.ColorTranslator]::FromHtml('#ffdf94'))
    $heading = [Drawing.Font]::new('Segoe UI', 34, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
    $caption = [Drawing.Font]::new('Segoe UI', 22, [Drawing.FontStyle]::Regular, [Drawing.GraphicsUnit]::Pixel)
    $tag = [Drawing.Font]::new('Segoe UI', 18, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
    try {
        foreach ($r in @(175,135,98,69)) { $g.FillEllipse($glow,527-$r,140-$r,2*$r,2*$r) }
        $g.FillRectangle($gold, 32,45,51,5)
        $g.DrawString($Kicker,$tag,$gold,28,63)
        $g.DrawString($Title,$heading,[Drawing.Brushes]::White,26,89)
        $g.DrawString($Line,$caption,[Drawing.Brushes]::White,28,165)
        $size = $g.MeasureString($Figure,$heading)
        $g.DrawString($Figure,$heading,[Drawing.Brushes]::White,[single](527-$size.Width/2),[single](150-$size.Height/2))
        $bitmap.Save((Join-Path $output "$Id.png"),[Drawing.Imaging.ImageFormat]::Png)
    } finally {
        foreach ($obj in @($heading,$caption,$tag,$background,$glow,$gold,$g,$bitmap)) {$obj.Dispose()}
    }
}
New-FixtureEventCard 'supply' 'DAILY SIGN-IN' 'Captain supplies' 'Collect today''s sign-in bonus.' '#123357' '#098a98' 'DAY'
New-FixtureEventCard 'blitz' 'GUILD BAR' 'Blitz registration' 'Confirm your team in the Guild Bar.' '#251b56' '#9c405f' '10+'
New-FixtureEventCard 'stars' 'AIRPORT' 'Midgard Snowfields' 'Earn stars to unlock three chests.' '#133451' '#496bbc' '30★'
New-FixtureEventCard 'outfits' 'BOUTIQUE' 'Tyltyl collection' 'Try on three outfits in the Dress Shop.' '#782342' '#d6633b' '3'
New-FixtureEventCard 'patrol' 'RECRUIT' 'Snowfield patrol' 'One hunter for one free Manda.' '#0a3f5a' '#308e94' '1'
New-FixtureEventCard 'daily' 'RECRUIT' 'Daily recruit' 'One free hunter each day.' '#263454' '#6963a2' '1'
New-FixtureEventCard 'wardrobe' 'OUTFITS' 'Tyltyl collection' 'One new outfit for one free Manda.' '#632a42' '#c35647' '1'
