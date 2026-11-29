<?php

declare(strict_types=1);

use App\Models\Batch;
use App\Models\Item;
use App\Models\Location;
use App\Models\User;
use Illuminate\Foundation\Testing\LazilyRefreshDatabase;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\File;

uses(LazilyRefreshDatabase::class);

beforeEach(function (): void {
    File::deleteDirectory(storage_path('framework/testing/export'));
});

afterEach(function (): void {
    File::deleteDirectory(storage_path('framework/testing/export'));
});

/**
 * Read one exported file back.
 *
 * @return array<int|string, mixed>
 */
function exported(string $dir, string $name): array
{
    return json_decode(File::get($dir.'/'.$name), true, flags: JSON_THROW_ON_ERROR);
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

    $this->artisan('freshguard:export', ['--dir' => $dir])->assertSuccessful();

    foreach (['manifest.json', 'users.json', 'locations.json', 'items.json', 'batches.json'] as $file) {
        expect(File::exists($dir.'/'.$file))->toBeTrue();
    }

    $manifest = exported($dir, 'manifest.json');
    expect($manifest['format'])->toBe(1)
        ->and($manifest['app'])->toBe('freshguard')
        ->and($manifest['tables'])->toMatchArray([
            'users' => 1,
            'locations' => 1,
            'items' => 1,
            'batches' => 1,
            'tags' => 2,
        ]);

    // A timestamp the importer can read, in UTC rather than the app's zone.
    $exportedAt = Carbon::parse($manifest['exported_at']);
    expect($exportedAt->utc()->toIso8601String())->toBe($manifest['exported_at']);

    $users = exported($dir, 'users.json');
    expect($users)->toHaveCount(1)
        ->and($users[0]['id'])->toBe($user->id)
        ->and($users[0]['name'])->toBe('Marcelo')
        ->and($users[0]['email'])->toBe('m@example.com')
        // The hash is written for the record; the importer ignores it.
        ->and($users[0]['password_hash'])->toBe($user->password);

    $locations = exported($dir, 'locations.json');
    expect($locations)->toHaveCount(1)
        ->and($locations[0]['id'])->toBe($location->id)
        ->and($locations[0]['expiration_notify_days'])->toBe(3)
        ->and($locations[0]['parent_id'])->toBeNull();

    $items = exported($dir, 'items.json');
    expect($items)->toHaveCount(1)
        ->and($items[0]['id'])->toBe($item->id)
        ->and($items[0]['barcode'])->toBe('7891000100103')
        ->and($items[0]['tags'])->toBe(['Dairy', 'fridge'])
        // Exported for verification only: quantity is computed in Go.
        ->and($items[0]['quantity'])->toBe(2);

    $batches = exported($dir, 'batches.json');
    expect($batches)->toHaveCount(1)
        ->and($batches[0]['id'])->toBe($batch->id)
        ->and($batches[0]['item_id'])->toBe($item->id)
        ->and($batches[0]['location_id'])->toBe($location->id)
        ->and($batches[0]['expires_at'])->toBe('2026-02-01')
        ->and($batches[0]['quantity'])->toBe(2);
});

test('exports an empty database without inventing rows', function (): void {
    $dir = storage_path('framework/testing/export');

    $this->artisan('freshguard:export', ['--dir' => $dir])->assertSuccessful();

    $manifest = exported($dir, 'manifest.json');
    expect($manifest['tables'])->toMatchArray([
        'users' => 0,
        'locations' => 0,
        'items' => 0,
        'batches' => 0,
        'tags' => 0,
    ]);
    expect(exported($dir, 'items.json'))->toBe([]);
});
