import * as THREE from 'three';
import type { HealthSnapshot } from '../types';

const noopRaycast = () => {};

function roundedRect(
	ctx: CanvasRenderingContext2D,
	x: number,
	y: number,
	w: number,
	h: number,
	r: number
): void {
	const radius = Math.min(r, w * 0.5, h * 0.5);
	ctx.beginPath();
	ctx.moveTo(x + radius, y);
	ctx.arcTo(x + w, y, x + w, y + h, radius);
	ctx.arcTo(x + w, y + h, x, y + h, radius);
	ctx.arcTo(x, y + h, x, y, radius);
	ctx.arcTo(x, y, x + w, y, radius);
	ctx.closePath();
}

function drawSkullIcon(ctx: CanvasRenderingContext2D, cx: number, cy: number, size: number): void {
	ctx.save();
	ctx.translate(cx, cy);
	const s = size / 24;
	ctx.scale(s, s);
	ctx.translate(-12, -12);
	ctx.fillStyle = '#a8a29e';
	ctx.strokeStyle = 'rgba(0,0,0,0.9)';
	ctx.lineWidth = 2.2;
	ctx.beginPath();
	ctx.arc(12, 10, 7, Math.PI, 0, false);
	ctx.lineTo(18.5, 14.5);
	ctx.lineTo(16, 17);
	ctx.lineTo(16, 20.5);
	ctx.lineTo(8, 20.5);
	ctx.lineTo(8, 17);
	ctx.lineTo(5.5, 14.5);
	ctx.closePath();
	ctx.fill();
	ctx.stroke();
	ctx.fillStyle = '#141210';
	ctx.beginPath();
	ctx.arc(9.2, 10.5, 1.9, 0, Math.PI * 2);
	ctx.arc(14.8, 10.5, 1.9, 0, Math.PI * 2);
	ctx.fill();
	ctx.restore();
}

export class NameplateSprite {
	readonly sprite: THREE.Sprite;
	private readonly canvas: HTMLCanvasElement;
	private readonly ctx: CanvasRenderingContext2D | null;
	private readonly texture: THREE.CanvasTexture;
	private readonly material: THREE.SpriteMaterial;
	private lastKey = '';

	private static readonly CANVAS_W = 320;
	private static readonly CANVAS_H = 112;
	private static readonly WORLD_W = 4.2;
	private static readonly WORLD_H = (4.2 * 112) / 320;

	constructor() {
		this.canvas = document.createElement('canvas');
		this.canvas.width = NameplateSprite.CANVAS_W;
		this.canvas.height = NameplateSprite.CANVAS_H;
		this.ctx = this.canvas.getContext('2d');

		this.texture = new THREE.CanvasTexture(this.canvas);
		this.texture.colorSpace = THREE.SRGBColorSpace;
		this.texture.minFilter = THREE.LinearFilter;
		this.texture.magFilter = THREE.LinearFilter;
		this.texture.generateMipmaps = false;

		this.material = new THREE.SpriteMaterial({
			map: this.texture,
			transparent: true,
			depthTest: false,
			depthWrite: false
		});

		this.sprite = new THREE.Sprite(this.material);
		this.sprite.scale.set(NameplateSprite.WORLD_W, NameplateSprite.WORLD_H, 1);
		this.sprite.renderOrder = 20;
		this.sprite.raycast = noopRaycast;
		this.sprite.frustumCulled = false;
	}

	update(
		visible: boolean,
		name: string | undefined,
		health: HealthSnapshot | undefined,
		isLocalPlayer: boolean,
		positionY: number
	): void {
		this.sprite.visible = visible;
		if (!visible) return;
		this.sprite.position.set(0, positionY, 0);

		const isDead = Boolean(health && health.current <= 0);
		const hpCur = health ? health.current : -1;
		const hpMax = health ? health.maximum : -1;
		const nextKey = `${name ?? ''}|${isLocalPlayer ? 1 : 0}|${isDead ? 1 : 0}|${hpCur}/${hpMax}`;
		if (nextKey === this.lastKey) return;
		this.lastKey = nextKey;

		this.redraw(name, health, isLocalPlayer, isDead);
	}

	private redraw(
		name: string | undefined,
		health: HealthSnapshot | undefined,
		isLocalPlayer: boolean,
		isDead: boolean
	): void {
		const ctx = this.ctx;
		if (!ctx) return;

		const W = NameplateSprite.CANVAS_W;
		const H = NameplateSprite.CANVAS_H;
		ctx.clearRect(0, 0, W, H);
		ctx.globalAlpha = isDead ? 0.78 : 1.0;

		const hasBar = Boolean(health && !isDead);
		const labelY = hasBar ? 42 : 58;

		if (name || isDead) {
			ctx.font = '600 24px Inter, system-ui, sans-serif';
			ctx.textBaseline = 'middle';
			const text = name ?? '';
			const textW = text ? ctx.measureText(text).width : 0;
			const skullW = isDead ? 28 : 0;
			const totalW = skullW + textW;
			let startX = (W - totalW) * 0.5;

			if (isDead) {
				drawSkullIcon(ctx, startX + 11, labelY, 22);
				startX += skullW;
			}
			if (text) {
				ctx.textAlign = 'left';
				ctx.lineJoin = 'round';
				ctx.lineWidth = 6;
				ctx.strokeStyle = 'rgba(0,0,0,0.92)';
				ctx.strokeText(text, startX, labelY);
				ctx.fillStyle = isDead ? '#a8a29e' : isLocalPlayer ? '#f4d793' : '#ece4d3';
				ctx.fillText(text, startX, labelY);
			}
		}

		if (hasBar && health) {
			const barW = 192;
			const barH = 26;
			const barX = (W - barW) * 0.5;
			const barY = 62;
			const pct = health.maximum > 0 ? Math.max(0, Math.min(1, health.current / health.maximum)) : 0;

			roundedRect(ctx, barX, barY, barW, barH, 4);
			ctx.fillStyle = 'rgba(20,18,16,0.9)';
			ctx.fill();
			ctx.lineWidth = 2;
			ctx.strokeStyle = '#565b64';
			ctx.stroke();

			if (pct > 0) {
				ctx.save();
				roundedRect(ctx, barX + 1, barY + 1, barW - 2, barH - 2, 3);
				ctx.clip();
				ctx.fillStyle = pct > 0.5 ? '#10b981' : pct > 0.25 ? '#f59e0b' : '#dc2626';
				ctx.fillRect(barX + 1, barY + 1, (barW - 2) * pct, barH - 2);
				ctx.restore();
			}

			ctx.font = '700 17px Inter, system-ui, sans-serif';
			ctx.textAlign = 'center';
			ctx.textBaseline = 'middle';
			const hpText = `${health.current}/${health.maximum}`;
			ctx.lineWidth = 4;
			ctx.strokeStyle = 'rgba(0,0,0,0.95)';
			ctx.strokeText(hpText, W * 0.5, barY + barH * 0.5 + 0.5);
			ctx.fillStyle = '#ffffff';
			ctx.fillText(hpText, W * 0.5, barY + barH * 0.5 + 0.5);
		}

		ctx.globalAlpha = 1.0;
		this.texture.needsUpdate = true;
	}

	dispose(): void {
		this.texture.dispose();
		this.material.dispose();
	}
}

interface ActiveHitPopup {
	sprite: THREE.Sprite;
	texture: THREE.CanvasTexture;
	material: THREE.SpriteMaterial;
	elapsed: number;
	duration: number;
	startY: number;
}

export class HitPopupManager {
	readonly group = new THREE.Group();
	private popups: ActiveHitPopup[] = [];

	spawn(damage: number, hitY: number): void {
		const canvas = document.createElement('canvas');
		canvas.width = 160;
		canvas.height = 64;
		const ctx = canvas.getContext('2d');
		if (ctx) {
			ctx.font = '800 36px Inter, system-ui, sans-serif';
			ctx.textAlign = 'center';
			ctx.textBaseline = 'middle';
			const label = `-${damage}`;
			ctx.lineJoin = 'round';
			ctx.lineWidth = 7;
			ctx.strokeStyle = 'rgba(0,0,0,0.95)';
			ctx.strokeText(label, 80, 32);
			ctx.fillStyle = '#f87171';
			ctx.fillText(label, 80, 32);
		}

		const texture = new THREE.CanvasTexture(canvas);
		texture.colorSpace = THREE.SRGBColorSpace;
		texture.generateMipmaps = false;

		const material = new THREE.SpriteMaterial({
			map: texture,
			transparent: true,
			depthTest: false,
			depthWrite: false
		});

		const sprite = new THREE.Sprite(material);
		sprite.scale.set(1.9, 0.76, 1);
		sprite.position.set((Math.random() - 0.5) * 0.3, hitY, 0);
		sprite.renderOrder = 25;
		sprite.raycast = noopRaycast;

		this.group.add(sprite);
		this.popups.push({
			sprite,
			texture,
			material,
			elapsed: 0,
			duration: 0.85,
			startY: hitY
		});
	}

	update(delta: number): void {
		if (this.popups.length === 0) return;
		for (let i = this.popups.length - 1; i >= 0; i--) {
			const p = this.popups[i];
			p.elapsed += delta;
			const t = Math.min(1, p.elapsed / p.duration);
			p.sprite.position.y = p.startY + t * 1.15;
			p.material.opacity = t < 0.65 ? 1 : 1 - (t - 0.65) / 0.35;

			if (p.elapsed >= p.duration) {
				this.group.remove(p.sprite);
				p.texture.dispose();
				p.material.dispose();
				this.popups.splice(i, 1);
			}
		}
	}

	clear(): void {
		for (const p of this.popups) {
			this.group.remove(p.sprite);
			p.texture.dispose();
			p.material.dispose();
		}
		this.popups = [];
	}

	dispose(): void {
		this.clear();
	}
}
