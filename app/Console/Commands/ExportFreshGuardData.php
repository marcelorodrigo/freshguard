<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Models\Batch;
use App\Models\Item;
use App\Models\Location;
use App\Models\User;
use Illuminate\Console\Command;
use Illuminate\Support\Carbon;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\File;
use RuntimeException;

/**
 * One-shot export of the database for the Go importer.
 *
 * Deleted together with `freshguard import` after cutover (step 10 of
 * docs/REWRITE.md). docs/import.md documents the files, the field list and the
 * runbook that uses them.
 */
final class ExportFreshGuardData extends Command
{
    /**
     * The name and signature of the console command.
     *
     * @var string
     */
    protected $signature = 'freshguard:export
                            {--dir=storage/export : Directory the JSON files are written to}';

    /**
     * The console command description.
     *
     * @var string
     */
    protected $description = 'Export the database as JSON for the Go importer';

    /**
     * Execute the console command.
     */
    public function handle(): int
    {
        $dir = (string) $this->option('dir');
        File::ensureDirectoryExists($dir);

        $users = User::query()->orderBy('id')->get();
        $locations = Location::query()->orderBy('id')->get();
        $items = Item::query()->orderBy('id')->get();
        $batches = Batch::query()->orderBy('id')->get();

        $this->write($dir, 'users.json', $users->map(fn (User $user): array => [
            'id' => $user->id,
            'name' => $user->name,
            'email' => $user->email,
            'is_admin' => (bool) $user->is_admin,
            'email_verified_at' => $this->timestamp($user->email_verified_at),
            // Exported so the old data is not lost before the app is deleted;
            // the importer deliberately ignores it.
            'password_hash' => $user->password,
            'created_at' => $this->timestamp($user->created_at),
            'updated_at' => $this->timestamp($user->updated_at),
        ])->all());

        $this->write($dir, 'locations.json', $locations->map(fn (Location $location): array => [
            'id' => $location->id,
            'name' => $location->name,
            'description' => $location->description,
            'expiration_notify_days' => $location->expiration_notify_days,
            'parent_id' => $location->parent_id,
            'created_at' => $this->timestamp($location->created_at),
            'updated_at' => $this->timestamp($location->updated_at),
        ])->all());

        $this->write($dir, 'items.json', $items->map(fn (Item $item): array => [
            'id' => $item->id,
            'name' => $item->name,
            'barcode' => $item->barcode,
            'description' => $item->description,
            'tags' => $item->tags === null ? null : array_values($item->tags),
            // The stored column is exported for verification only: the Go
            // schema computes quantity from the batches.
            'quantity' => $item->quantity,
            'created_at' => $this->timestamp($item->created_at),
            'updated_at' => $this->timestamp($item->updated_at),
        ])->all());

        $this->write($dir, 'batches.json', $batches->map(fn (Batch $batch): array => [
            'id' => $batch->id,
            'item_id' => $batch->item_id,
            'location_id' => $batch->location_id,
            'expires_at' => $batch->expires_at?->format('Y-m-d'),
            'quantity' => $batch->quantity,
            'created_at' => $this->timestamp($batch->created_at),
            'updated_at' => $this->timestamp($batch->updated_at),
        ])->all());

        // The manifest goes last: an interrupted export must not claim rows
        // that never reached their file.
        $manifest = [
            'format' => 1,
            'app' => 'freshguard',
            'app_version' => $this->appVersion(),
            'exported_at' => Carbon::now()->utc()->toIso8601String(),
            'tables' => [
                'users' => $users->count(),
                'locations' => $locations->count(),
                'items' => $items->count(),
                'batches' => $batches->count(),
                'tags' => $this->distinctTagCount($items),
            ],
        ];
        $this->write($dir, 'manifest.json', $manifest);

        $this->table(['file', 'rows'], [
            ['users.json', $users->count()],
            ['locations.json', $locations->count()],
            ['items.json', $items->count()],
            ['batches.json', $batches->count()],
            ['tags', $manifest['tables']['tags']],
        ]);
        $this->line("export written to {$dir}");
        $this->line('verify it with: bin/freshguard import --dir '.$dir.' --dry-run');

        return self::SUCCESS;
    }

    /**
     * Write one JSON file.
     *
     * @param  array<array-key, mixed>  $data
     */
    private function write(string $dir, string $name, array $data): void
    {
        $json = json_encode(
            $data,
            JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE,
        );

        if ($json === false) {
            throw new RuntimeException("encode {$name}: ".json_last_error_msg());
        }

        File::put($dir.'/'.$name, $json."\n");
    }

    /**
     * Format a model timestamp as RFC3339 UTC, the shape the importer reads.
     */
    private function timestamp(?Carbon $value): ?string
    {
        return $value?->copy()->utc()->toIso8601String();
    }

    /**
     * Count the distinct tag names, case-insensitively, the way the importer
     * merges them.
     *
     * @param  Collection<int, Item>  $items
     */
    private function distinctTagCount(Collection $items): int
    {
        $names = [];

        foreach ($items as $item) {
            foreach ($item->tags ?? [] as $tag) {
                if (! is_string($tag)) {
                    continue;
                }

                $name = mb_strtolower(trim($tag));
                if ($name !== '') {
                    $names[$name] = true;
                }
            }
        }

        return count($names);
    }

    /**
     * Read the version an operator sees, without inventing one.
     */
    private function appVersion(): string
    {
        $configured = config('app.version');
        if (is_string($configured) && $configured !== '') {
            return $configured;
        }

        $composer = base_path('composer.json');
        if (! File::exists($composer)) {
            return 'unknown';
        }

        $data = json_decode((string) File::get($composer), true);

        if (is_array($data) && isset($data['version']) && is_string($data['version'])) {
            return $data['version'];
        }

        return 'unknown';
    }
}
