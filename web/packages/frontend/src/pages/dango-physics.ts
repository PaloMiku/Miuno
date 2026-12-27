/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import Matter from 'matter-js';

export function createTower(cells: number[], score: number) {
	const engine = Matter.Engine.create({ positionIterations: 8, constraintIterations: 3 });
	const world = engine.world;
	const plate = Matter.Bodies.rectangle(110, 248, 92, 15, { isStatic: true, chamfer: { radius: 6 } });
	Matter.Composite.add(world, plate);
	const layers: Matter.Body[] = [];
	let falling: Matter.Body | undefined;
	let landing = 0;

	function add(x: number, y: number, level: number) {
		const body = Matter.Bodies.rectangle(x + 30, y, 54, 31, {
			chamfer: { radius: 13 },
			friction: 0.65,
			frictionAir: 0.012,
			restitution: 0.26,
			density: level >= 5 && level % 5 === 4 ? 0.002 : 0.001,
		});
		Matter.Composite.add(world, body);
		return body;
	}

	// Two elastic bonds resist rolling while the stack absorbs the impact.
	// Anchor to the saved rest pose so drift never changes the scored landing.
	function bond(body: Matter.Body, x: number, level: number) {
		const support = level - 1;
		for (const offset of [-16, 16]) {
			Matter.Composite.add(world, Matter.Constraint.create({
				pointA: { x: x + 30 + offset, y: 225 - level * 31 },
				bodyB: body,
				pointB: { x: offset, y: 0 },
				length: 0,
				stiffness: support >= 5 && support % 5 === 0 ? 0.13 : 0.055,
				damping: 0.12,
			}));
		}
		layers.push(body);
		if (layers.length > 8) {
			const oldest = layers.shift();
			if (oldest) {
				for (const joint of world.constraints.slice()) {
					if (joint.bodyB === oldest) Matter.Composite.remove(world, joint);
				}
				Matter.Composite.remove(world, oldest);
			}
		}
	}

	for (const [i, x] of cells.entries()) {
		const level = score - cells.length + i;
		bond(add(x, 225 - level * 31, level), x, level);
	}

	function release(x: number, level: number) {
		falling = add(x, 26 - Math.max(0, level - 5) * 31, level);
		landing = 225 - level * 31;
	}

	function settle(x: number, level: number, lost: boolean) {
		if (!falling) return;
		if (lost) {
			for (const joint of world.constraints.slice()) Matter.Composite.remove(world, joint);
			const direction = Math.sign(x + 30 - (layers.at(-1)?.position.x ?? 110));
			for (const [i, body] of layers.entries()) {
				Matter.Body.setVelocity(body, { x: direction * (i + 1) * 0.68, y: body.velocity.y });
			}
		} else {
			bond(falling, x, level);
			falling = undefined;
		}
	}

	function step() {
		Matter.Engine.update(engine, 1000 / 120);
		return falling && (falling.position.y >= landing - 1 || falling.velocity.y <= 0);
	}

	function poses() {
		return (falling ? [...layers, falling] : layers).map(body => {
			const { x, y } = body.position;
			const angle = body.angle * 180 / Math.PI;
			return 'translate(' + x + ' ' + y + ') rotate(' + angle + ')';
		});
	}

	return { release, step, settle, poses };
}
