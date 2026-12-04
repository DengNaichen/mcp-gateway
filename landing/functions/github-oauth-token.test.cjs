const assert = require('node:assert/strict');
const { once } = require('node:events');
const { createServer } = require('node:http');
const { test } = require('node:test');
const exchange = require('./github-oauth-token.func/index.cjs');

test('the production endpoint exchanges OAuth grants with GitHub', async (t) => {
	const env = {
		GATEWAY_GITHUB_OAUTH_CLIENT_ID: 'fake-client',
		GATEWAY_GITHUB_OAUTH_CLIENT_SECRET: 'fake-app-secret',
	};
	for (const [key, value] of Object.entries(env)) {
		const previous = process.env[key];
		process.env[key] = value;
		t.after(() => {
			if (previous === undefined) delete process.env[key];
			else process.env[key] = previous;
		});
	}

	const nativeFetch = globalThis.fetch;
	const server = createServer(exchange).listen(0, '127.0.0.1');
	t.after(() => server.close());
	await once(server, 'listening');
	const endpoint = `http://127.0.0.1:${server.address().port}/api/github/oauth/token`;
	const calls = [];
	let githubResult = { access_token: 'test-token', token_type: 'bearer', scope: 'public_repo' };
	t.mock.method(globalThis, 'fetch', async (url, options) => {
		calls.push({ url, options });
		return Response.json(githubResult);
	});

	const head = await nativeFetch(endpoint, { method: 'HEAD' });
	assert.equal(head.status, 204);
	assert.equal(head.headers.get('x-gateway-github-oauth-client-id'), env.GATEWAY_GITHUB_OAUTH_CLIENT_ID);
	assert.equal(head.headers.get('cache-control'), 'no-store');

	const grant = {
		client_id: 'fake-client',
		grant_type: 'authorization_code',
		code: 'test-code',
		code_verifier: 'x'.repeat(43),
		redirect_uri: 'http://127.0.0.1:49152/callback',
	};
	const send = (fields) => nativeFetch(endpoint, { method: 'POST', body: new URLSearchParams(fields) });
	for (const invalid of [
		{ client_id: 'foreign-client' },
		{ client_secret: 'foreign-secret' },
		{ redirect_uri: 'https://foreign.example/callback' },
		{ code_verifier: 'short' },
	]) {
		assert.equal((await send({ ...grant, ...invalid })).status, 400);
	}
	assert.equal(calls.length, 0);

	const authorization = await send({ ...grant, resource: 'ignored' });
	assert.equal(authorization.status, 200);
	assert.equal(authorization.headers.get('cache-control'), 'no-store');
	assert.deepEqual(await authorization.json(), githubResult);
	assert.equal(calls[0].url, 'https://github.com/login/oauth/access_token');
	assert.equal(calls[0].options.redirect, 'error');
	assert.deepEqual(Object.fromEntries(calls[0].options.body), {
		...grant,
		client_secret: env.GATEWAY_GITHUB_OAUTH_CLIENT_SECRET,
	});

	const refresh = { client_id: 'fake-client', grant_type: 'refresh_token', refresh_token: 'test-refresh-token' };
	assert.equal((await send(refresh)).status, 200);
	assert.deepEqual(Object.fromEntries(calls[1].options.body), {
		...refresh,
		client_secret: env.GATEWAY_GITHUB_OAUTH_CLIENT_SECRET,
	});

	githubResult = { error: 'bad_refresh_token', error_description: 'private provider details' };
	const rejected = await send(refresh);
	assert.equal(rejected.status, 400);
	assert.deepEqual(await rejected.json(), { error: 'bad_refresh_token' });
});
