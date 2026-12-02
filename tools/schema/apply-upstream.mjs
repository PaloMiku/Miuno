/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * apply-upstream.mjs applies the upstream Misskey migrations to a PostgreSQL
 * database.
 *
 * The upstream migrations are plain TypeORM migration classes whose `up`
 * method only ever calls `queryRunner.query(...)` with raw SQL. This script
 * therefore does not need TypeORM at all: it loads the migration modules,
 * hands them a query runner that forwards the SQL to the database, and records
 * the statements.
 *
 * Usage:
 *   node apply-upstream.mjs <migration-dir> <connection-url>
 */

import { readdir } from 'node:fs/promises';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import pg from 'pg';

const [migrationDir, connectionUrl] = process.argv.slice(2);

if (!migrationDir || !connectionUrl) {
	console.error('usage: node apply-upstream.mjs <migration-dir> <connection-url>');
	process.exit(2);
}

const pool = new pg.Pool({ connectionString: connectionUrl });

// makeQueryRunner returns the subset of the TypeORM query runner that the
// upstream migrations actually use.
//
// Only one migration uses the query builder, and only in the shape
// update(table).set(values).where(clause, params).execute(), so the stub
// implements exactly that.
function makeQueryRunner() {
	const state = { table: '', values: {}, where: '', params: {} };

	const builder = {
		update(table) {
			state.table = table;
			return builder;
		},
		set(values) {
			state.values = values;
			return builder;
		},
		where(clause, params) {
			state.where = clause;
			state.params = params ?? {};
			return builder;
		},
		async execute() {
			const columns = Object.keys(state.values);
			const assignments = columns.map((column, index) => `"${column}" = $${index + 1}`);
			const parameters = columns.map((column) => state.values[column]);

			let where = state.where;
			let next = columns.length + 1;
			for (const [name, value] of Object.entries(state.params)) {
				where = where.split(`:${name}`).join(`$${next}`);
				parameters.push(value);
				next += 1;
			}

			const sql = `UPDATE "${state.table}" SET ${assignments.join(', ')} WHERE ${where}`;
			return pool.query(sql, parameters);
		},
	};

	return {
		async query(sql, parameters) {
			const result = await pool.query(sql, parameters);
			// TypeORM returns the rows array directly for select statements.
			return result.rows;
		},
		connection: {
			createQueryBuilder() {
				return builder;
			},
		},
	};
}

// migrationOrder sorts the migration files the way TypeORM does, by the
// timestamp in the file name.
function migrationOrder(files) {
	return files.slice().sort((a, b) => {
		const left = Number.parseInt(path.basename(a).split('-')[0], 10);
		const right = Number.parseInt(path.basename(b).split('-')[0], 10);
		return left - right;
	});
}

const files = (await readdir(migrationDir))
	.filter((name) => name.endsWith('.js'))
	.map((name) => path.join(migrationDir, name));

const ordered = migrationOrder(files);
console.log(`applying ${ordered.length} migrations`);

let applied = 0;
for (const file of ordered) {
	const module = await import(pathToFileURL(file).href);
	const MigrationClass = Object.values(module).find(
		(value) => typeof value === 'function' && typeof value.prototype?.up === 'function',
	);

	if (!MigrationClass) {
		throw new Error(`no migration class found in ${file}`);
	}

	const migration = new MigrationClass();
	const runner = makeQueryRunner();

	try {
		await migration.up(runner);
	} catch (error) {
		console.error(`failed to apply ${path.basename(file)}: ${error.message}`);
		if (error.query) {
			console.error(`  statement: ${error.query}`);
		}
		await pool.end();
		process.exit(1);
	}

	applied += 1;
	if (applied % 25 === 0) {
		console.log(`  ${applied}/${ordered.length}`);
	}
}

console.log(`applied ${applied} migrations`);
await pool.end();
