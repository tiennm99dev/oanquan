import { defineConfig, devices } from '@playwright/test';

const HOST = '127.0.0.1';

/**
 * The main server runs the real turn clock and grace windows far longer than
 * any test needs, with animations shortened so bot and online games finish
 * quickly. The fast server gives clock.spec.js and animation.spec.js a 5 second
 * turn limit and full-length animations, the two settings their timing
 * assertions depend on.
 */
const MAIN_PORT = 4173;
const FAST_PORT = 4174;

/**
 * CI installs Playwright's own Chromium. Some machines cannot reach that
 * download, so a locally installed browser can be used instead by setting
 * PLAYWRIGHT_CHANNEL=chrome (or msedge). Both drive the same engine.
 */
const channel = process.env.PLAYWRIGHT_CHANNEL;

/**
 * @param {number} port
 * @param {Record<string, string>} env
 */
function server(port, env) {
	return {
		command: 'go run ./cmd/oanquan-server',
		cwd: '../server',
		url: `http://${HOST}:${port}/healthz`,
		// A server left over from an earlier run would answer on this port with
		// a different turn limit, and the suite would pass or fail against the
		// wrong rules. Failing loudly is the safer default.
		reuseExistingServer: false,
		timeout: 120_000,
		stdout: 'pipe',
		stderr: 'pipe',
		env: {
			OANQUAN_ADDR: `${HOST}:${port}`,
			OANQUAN_WEB_DIR: '../web/build',
			...env
		}
	};
}

export default defineConfig({
	testDir: './e2e',
	// A whole game per test, including a bot that deliberately pauses to think.
	timeout: 60_000,
	expect: { timeout: 10_000 },
	fullyParallel: false,
	forbidOnly: !!process.env.CI,
	retries: process.env.CI ? 1 : 0,
	workers: 1,
	reporter: process.env.CI ? [['github'], ['list']] : [['list']],

	use: {
		trace: 'retain-on-failure',
		...devices['Desktop Chrome'],
		...(channel ? { channel } : {})
	},

	projects: [
		{
			name: 'main',
			testIgnore: [/clock\.spec\.js/, /animation\.spec\.js/],
			use: {
				baseURL: `http://${HOST}:${MAIN_PORT}`,
				// Most specs want the board to land at once rather than replay.
				reducedMotion: 'reduce'
			}
		},
		{
			name: 'fast',
			testMatch: [/clock\.spec\.js/, /animation\.spec\.js/],
			use: {
				baseURL: `http://${HOST}:${FAST_PORT}`,
				reducedMotion: 'no-preference'
			}
		}
	],

	webServer: [
		server(MAIN_PORT, {
			OANQUAN_TURN_LIMIT: '120s',
			OANQUAN_GRACE: '25s',
			OANQUAN_ANIMATION_SCALE: '0.05'
		}),
		server(FAST_PORT, {
			OANQUAN_TURN_LIMIT: '5s',
			OANQUAN_GRACE: '25s',
			OANQUAN_ANIMATION_SCALE: '1'
		})
	]
});
