import * as THREE from 'three';

export interface SkyEnvironmentHandle {
	texture: THREE.Texture;
	dispose: () => void;
}

const SKY_DOME_VERTEX = /* glsl */ `
varying vec3 vLocalDir;
void main() {
	vLocalDir = normalize(position);
	gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
}
`;

const SKY_DOME_FRAGMENT = /* glsl */ `
uniform vec3 uSkyColor;
uniform vec3 uHorizonColor;
uniform vec3 uGroundColor;
varying vec3 vLocalDir;

void main() {
	float y = vLocalDir.y;
	vec3 col;
	if (y >= 0.0) {
		float t = pow(clamp(y, 0.0, 1.0), 0.55);
		col = mix(uHorizonColor, uSkyColor, t);
	} else {
		float t = pow(clamp(-y, 0.0, 1.0), 0.65);
		col = mix(uHorizonColor, uGroundColor, t);
	}
	gl_FragColor = vec4(col, 1.0);
}
`;

/**
 * Generates a lightweight PMREM environment texture from a procedural sky/horizon/ground
 * gradient dome so PBR materials receive soft coastal ambient bounce without external HDRIs.
 */
export function createSkyEnvironmentTexture(
	renderer: THREE.WebGLRenderer,
	skyColor: string,
	horizonColor: string,
	groundColor: string
): SkyEnvironmentHandle {
	const pmrem = new THREE.PMREMGenerator(renderer);
	pmrem.compileEquirectangularShader();

	const envScene = new THREE.Scene();
	const geom = new THREE.SphereGeometry(10, 24, 16);
	const mat = new THREE.ShaderMaterial({
		side: THREE.BackSide,
		vertexShader: SKY_DOME_VERTEX,
		fragmentShader: SKY_DOME_FRAGMENT,
		uniforms: {
			uSkyColor: { value: new THREE.Color(skyColor) },
			uHorizonColor: { value: new THREE.Color(horizonColor) },
			uGroundColor: { value: new THREE.Color(groundColor) }
		}
	});
	const dome = new THREE.Mesh(geom, mat);
	envScene.add(dome);

	const rt = pmrem.fromScene(envScene, 0.04);

	geom.dispose();
	mat.dispose();
	pmrem.dispose();

	return {
		texture: rt.texture,
		dispose: () => {
			rt.dispose();
		}
	};
}
