param(
    [Parameter(Mandatory)][string] $Directory
)

$ErrorActionPreference = 'Stop'
$rows = @(Import-Csv -LiteralPath (Join-Path $Directory 'samples.csv'))
if ($rows.Count -lt 2 -or [int]$rows[0].seq -ne 0) {
    throw 'Expected an initial baseline and at least one interval.'
}

function CpuRate($a, $b) {
    $ticks = [long]$b.process_cpu_ticks - [long]$a.process_cpu_ticks
    $ns = [long]$b.elapsed_ns - [long]$a.elapsed_ns
    return 1e5 * $ticks / $ns
}

function Distribution($values) {
    [double[]]$ordered = @($values)
    [array]::Sort($ordered)
    $n = $ordered.Count
    if (!$n) { return $null }
    $sum = ($ordered | Measure-Object -Sum).Sum
    [ordered]@{
        min = $ordered[0]
        mean = $sum / $n
        median = ($ordered[[math]::Floor(($n - 1) / 2)] + $ordered[[math]::Floor($n / 2)]) / 2
        p95 = $ordered[[math]::Ceiling(0.95 * $n) - 1]
        p99 = $ordered[[math]::Ceiling(0.99 * $n) - 1]
        max = $ordered[-1]
    }
}

function WindowRates([int]$length, [int]$step) {
    for ($i = $length; $i -lt $rows.Count; $i += $step) {
        $a = $rows[$i - $length]
        $b = $rows[$i]
        [pscustomobject]@{
            endSeq = $i
            seconds = ([long]$b.elapsed_ns - [long]$a.elapsed_ns) / 1e9
            cpu = CpuRate $a $b
            captureMS = ($capturePrefix[$i] - $capturePrefix[$i - $length]) / (1000.0 * $length)
            millionCyclesPerSecond = ([long]$b.cycles - [long]$a.cycles) * 1000.0 / ([long]$b.elapsed_ns - [long]$a.elapsed_ns)
            privateMiB = [long]$b.private_ws / 1MB
            commitMiB = [long]$b.private_commit / 1MB
            handles = [int]$b.handles
        }
    }
}

$first = $rows[0]
$last = $rows[-1]
$hasSplit = $null -ne $first.PSObject.Properties['kernel_ticks']
$hasStages = $null -ne $first.PSObject.Properties['process_us']
if ($hasSplit) {
    $kernelMs = ([long]$last.kernel_ticks - [long]$first.kernel_ticks) / 1e4
    $userMs = ([long]$last.user_ticks - [long]$first.user_ticks) / 1e4
    $seconds = [long]$last.elapsed_ns / 1e9
    if ([long]$first.kernel_ticks + [long]$first.user_ticks -ne [long]$first.process_cpu_ticks) {
        throw 'Incorrect baseline kernel/user time split.'
    }
}
$intervals = $rows[1..($rows.Count-1)]
$capturePrefix = [long[]]::new($rows.Count)
$index = 0
foreach ($row in $intervals) {
    $prev = $rows[$index]
    $index++
    $capturePrefix[$index] = $capturePrefix[$index - 1] + [long]$row.capture_us
    if ($hasStages -and ($row.system_us -notmatch '^\d+$' -or $row.process_us -notmatch '^\d+$' -or
        [long]$row.system_us + [long]$row.process_us -gt [long]$row.capture_us)) {
        throw "Inconsistent query durations at sequence $index"
    }
    if ($hasSplit -and (
        [long]$row.kernel_ticks + [long]$row.user_ticks -ne [long]$row.process_cpu_ticks -or
        [long]$row.kernel_ticks -lt [long]$prev.kernel_ticks -or
        [long]$row.user_ticks -lt [long]$prev.user_ticks -or
        $row.source -notin 'pcw-v2', 'perflib-v2', 'nt5' -or
        ($row.source -ne $prev.source -and ([int]$row.quality -band 1) -eq 0))) {
        throw "Incorrect CPU split or source transition at sequence $index"
    }
    if ([int]$row.seq -ne $index -or [long]$row.elapsed_ns -le [long]$prev.elapsed_ns -or
        [long]$row.process_cpu_ticks -lt [long]$prev.process_cpu_ticks -or
        [long]$row.elapsed_ns - [long]$prev.elapsed_ns -ne [long]$row.interval_ns -or
        [long]$row.busy_ticks -gt [long]$row.system_ticks -or
        [int]$row.compared + [int]$row.new + [int]$row.invalid -ne [int]$row.pids) {
        throw "Inconsistent sample at sequence $index"
    }
}

$minutes = @(WindowRates 60 60)
$rolling = @(WindowRates 60 1)
$over = @($rolling | Where-Object cpu -gt 5)
$five = @(WindowRates 300 300)
$auditPath = Join-Path $Directory 'coverage.csv'
$audit = $null
if (Test-Path -LiteralPath $auditPath) {
    $checks = @(Import-Csv -LiteralPath $auditPath)
    $seen = @{}
    foreach ($check in $checks) {
        $i = [int]$check.seq
        if ($i -le 0 -or $i -gt $index -or $i % 30 -ne 0 -or $seen.ContainsKey($i) -or
            $check.unix_ms -ne $rows[$i].unix_ms -or $check.sampled -ne $rows[$i].pids -or
            [int]$check.matched + [int]$check.missing -ne [int]$check.stable) {
            throw "Invalid audit at sequence $i"
        }
        $seen[$i] = $true
    }
    $valid = @($checks | Where-Object { $_.status -eq 'ok' -and [int]$_.stable -gt 0 })
    $audit = [ordered]@{
        expected = [math]::Floor($index / 30)
        total = $checks.Count
        valid = $valid.Count
        stable = ($valid | Measure-Object stable -Sum).Sum
        matched = ($valid | Measure-Object matched -Sum).Sum
        missing = ($valid | Measure-Object missing -Sum).Sum
        extra = ($valid | Measure-Object extra -Sum).Sum
        outsideBoth = ($valid | Measure-Object outside_both -Sum).Sum
        maxLeadMS = ($valid | Measure-Object before_gap_ms -Maximum).Maximum
        maxLagMS = ($valid | Measure-Object after_gap_ms -Maximum).Maximum
    }
}

[ordered]@{
    start = [DateTimeOffset]::FromUnixTimeMilliseconds([long]$first.unix_ms).ToLocalTime().ToString('o')
    end = [DateTimeOffset]::FromUnixTimeMilliseconds([long]$last.unix_ms).ToLocalTime().ToString('o')
    seconds = [long]$last.elapsed_ns / 1e9
    intervals = $intervals.Count
    badFrames = @($intervals | Where-Object { [int]$_.quality -ne 0 }).Count
    missedTicks = ($intervals | Measure-Object skipped -Sum).Sum
    cpuMS = ([long]$last.process_cpu_ticks - [long]$first.process_cpu_ticks) / 1e4
    cpuMSPerSecond = CpuRate $first $last
    cpuSplit = if ($hasSplit) {
        [ordered]@{
            kernelMS = $kernelMs
            userMS = $userMs
            kernelMSPerSecond = $kernelMs / $seconds
            userMSPerSecond = $userMs / $seconds
            kernelPercent = if (($kernelMs + $userMs) -gt 0) { 100 * $kernelMs / ($kernelMs + $userMs) }
        }
    }
    sources = if ($hasSplit) { @($rows.source | Sort-Object -Unique) }
    cyclesPerSecond = ([long]$last.cycles - [long]$first.cycles) / ([long]$last.elapsed_ns / 1e9)
    fixedMinutes = $minutes
    fixedOver = @($minutes | Where-Object cpu -gt 5).Count
    fiveMinuteBlocks = $five
    rollingCount = $rolling.Count
    rollingOver = $over.Count
    rollingCaptureMS = if ($rolling.Count) { Distribution $rolling.captureMS }
    rollingMillionCycles = if ($rolling.Count) { Distribution $rolling.millionCyclesPerSecond }
    overBudgetCaptureMS = if ($over.Count) { Distribution $over.captureMS }
    overBudgetMillionCycles = if ($over.Count) { Distribution $over.millionCyclesPerSecond }
    rollingRates = if ($rolling.Count) { Distribution $rolling.cpu }
    rollingWorst = $rolling | Sort-Object cpu -Descending | Select-Object -First 1
    cpuAfterFiveMinutes = if ($index -gt 300) { CpuRate $rows[300] $last }
    captureUS = Distribution $intervals.capture_us
    stagesUS = if ($hasStages) {
        [ordered]@{
            system = Distribution $intervals.system_us
            processes = Distribution $intervals.process_us
            remainder = Distribution ($intervals | ForEach-Object { [long]$_.capture_us - [long]$_.system_us - [long]$_.process_us })
        }
    }
    intervalMS = Distribution ($intervals | ForEach-Object { [long]$_.interval_ns / 1e6 })
    pidCount = Distribution $intervals.pids
    threads = Distribution $intervals.threads
    pidSamples = ($intervals | Measure-Object pids -Sum).Sum
    comparable = ($intervals | Measure-Object compared -Sum).Sum
    new = ($intervals | Measure-Object new -Sum).Sum
    invalid = ($intervals | Measure-Object invalid -Sum).Sum
    accountedPercentOfBusy = if (($busy = ($intervals | Measure-Object busy_ticks -Sum).Sum) -gt 0) {
        100 * ($intervals | Measure-Object accounted_ticks -Sum).Sum / $busy
    }
    mask = @($rows.mask | Sort-Object -Unique)
    privateMiB = Distribution ($rows | ForEach-Object { [long]$_.private_ws / 1MB })
    commitMiB = Distribution ($rows | ForEach-Object { [long]$_.private_commit / 1MB })
    totalWSMiB = Distribution ($rows | ForEach-Object { [long]$_.working_set / 1MB })
    peakWSMiB = [long]$last.peak_working_set / 1MB
    finalPrivateMiB = [long]$last.private_ws / 1MB
    finalCommitMiB = [long]$last.private_commit / 1MB
    handles = Distribution $rows.handles
    audit = $audit
} | ConvertTo-Json -Depth 5
