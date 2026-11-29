<?php

declare(strict_types=1);

use App\Models\Batch;
use App\Models\Item;
use App\Models\Location;
use App\Models\User;
use Illuminate\Foundation\Testing\LazilyRefreshDatabase;
use Illuminate\Foundation\Testing\TestCase;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\File;
use Illuminate\Testing\PendingCommand;
use RuntimeException;

uses(LazilyRefreshDatabase::class);

beforeEach(function (): void {
    File::deleteDirectory(storage_path('framework/testing/export'));
});

afterEach(function (): void {
    File::deleteDirectory(storage_path('framework/testing/export'));
});

/**
 * Run the export and fail the test when it does not exit cleanly.
 */
function exportTo(TestCase $test, string $dir): void
{
    /** @var PendingCommand $command */
    $command = $test->artisan('freshguard:export', ['--dir' => $dir]);
    $command->assertSuccessful();
}

/**
 * Read one exported table back.
 *
 * @return list<array<array-key, mixed>>
 */
function exportedRows(string $dir, string $name): array
{
    $decoded = json_decode(File::get($dir.'/'.$name), true, 512, JSON_THROW_ON_ERROR);

    if (! is_array($decoded)) {
        throw new RuntimeException($name.' is not a JSON array');
    }

    $rows = [];
    foreach ($decoded as $key => $row) {
        if (! is_int($key) || ! is_array($row)) {
            throw new RuntimeException($name.': row '.$key.' is not a JSON object');
        }

        $rows[] = $row;
    }

    return $rows;
}

/**
 * Read the manifest back.
 *
 * @return array<array-key, mixed>
 */
function exportedManifest(string $dir): array
{
    $manifest = json_decode(File::get($dir.'/manifest.json'), true, 512, JSON_THROW_ON_ERROR);

    if (! is_array($manifest)) {
        throw new RuntimeException('manifest.json is not a JSON object');
    }

    return $manifest;
}

/**
 * Read the table counts out of the manifest.
 *
 * @return array<array-key, mixed>
 */
function exportedTables(string $dir): array
{
    $tables = exportedManifest($dir)['tables'] ?? [];

    if (! is_array($tables)) {
        throw new RuntimeException('manifest.json has no tables object');
    }

    return $tables;
}

test('exports users, locations, items and batches', function (): void {
    $user = User::factory()->create(['name' => 'Marcelo', 'email' => 'm@example.com']);
    $location = Location::factory()->create(['name' => 'Fridge', 'expiration_notify_days' => 3]);
    $item = Item::factory()
        ->withTags(['Dairy', 'fridge'])
        ->create(['name' => 'Whole milk', 'barcode' => '7891000100103']);
    $batch = Batch::factory()->create([
        'item_id' => $item->id,
        'location_id' => $location->id,
        'expires_at' => '2026-02-01',
        'quantity' => 2,
    ]);

    $dir = storage_path('framework/testing/export');

    exportTo($this, $dir);

    foreach (['manifest.json', 'users.json', 'locations.json', 'items.json', 'batches.json'] as $file) {
        expect(File::exists($dir.'/'.$file))->toBeTrue();
    }

    $manifest = exportedManifest($dir);
    expect($manifest['format'])->toBe(1)
        ->and($manifest['app'])->toBe('freshguard')
        ->and(exportedTables($dir))->toMatchArray([
            'users' => 1,
            'locations' => 1,
            'items' => 1,
            'batches' => 1,
            'tags' => 2,
        ]);

    // A timestamp the importer can read, in UTC rather than the app's zone.
    $exportedAt = $manifest['exported_at'] ?? null;
    if (! is_string($exportedAt)) {
        $this->fail('manifest.json carries no exported_at string');
    }
    expect(Carbon::parse($exportedAt)->utc()->toIso8601String())->toBe($exportedAt);

    $users = exportedRows($dir, 'users.json');
    expect($users)->toHaveCount(1)
        ->and($users[0]['id'])->toBe($user->id)
        ->and($users[0]['name'])->toBe('Marcelo')
        ->and($users[0]['email'])->toBe('m@example.com')
        // The hash is written for the record; the importer ignores it.
        ->and($users[0]['password_hash'])->toBe($user->password);

    $locations = exportedRows($dir, 'locations.json');
    expect($locations)->toHaveCount(1)
        ->and($locations[0]['id'])->toBe($location->id)
        ->and($locations[0]['expiration_notify_days'])->toBe(3)
        ->and($locations[0]['parent_id'])->toBeNull();

    $items = exportedRows($dir, 'items.json');
    expect($items)->toHaveCount(1)
        ->and($items[0]['id'])->toBe($item->id)
        ->and($items[0]['barcode'])->toBe('7891000100103')
        ->and($items[0]['tags'])->toBe(['Dairy', 'fridge'])
        // Exported for verification only: quantity is computed in Go.
        ->and($items[0]['quantity'])->toBe(2);

    $batches = exportedRows($dir, 'batches.json');
    expect($batches)->toHaveCount(1)
        ->and($batches[0]['id'])->toBe($batch->id)
        ->and($batches[0]['item_id'])->toBe($item->id)
        ->and($batches[0]['location_id'])->toBe($location->id)
        ->and($batches[0]['expires_at'])->toBe('2026-02-01')
        ->and($batches[0]['quantity'])->toBe(2);
});

test('exports an empty database without inventing rows', function (): void {
    $dir = storage_path('framework/testing/export');

    exportTo($this, $dir);

    expect(exportedTables($dir))->toMatchArray([
        'users' => 0,
        'locations' => 0,
        'items' => 0,
        'batches' => 0,
        'tags' => 0,
    ]);
    expect(exportedRows($dir, 'items.json'))->toBe([]);
});
