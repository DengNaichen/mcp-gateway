const githubTokenURL = 'https://github.com/login/oauth/access_token';
const maxBodyBytes = 4096;
const knownErrors = new Set([
	'bad_verification_code', 'incorrect_client_credentials', 'redirect_uri_mismatch',
	'bad_refresh_token', 'invalid_grant', 'invalid_client', 'expired_token',
]);

function send(res, status, body) {
	res.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store' });
	res.end(body === undefined ? undefined : JSON.stringify(body));
}

function tokenGrant(input) {
	const grantType = input.get('grant_type');
	if (grantType === 'refresh_token') {
		const refreshToken = input.get('refresh_token');
		if (refreshToken && /^[!-~]{1,512}$/.test(refreshToken)) {
			return { grant_type: grantType, refresh_token: refreshToken };
		}
	}
	if (grantType === 'authorization_code') {
		const code = input.get('code');
		const verifier = input.get('code_verifier');
		const redirect = input.get('redirect_uri');
		const loopback = /^http:\/\/127\.0\.0\.1:([1-9]\d{0,4})\/callback$/.exec(redirect);
		if (code && /^[!-~]{1,512}$/.test(code) && /^[A-Za-z0-9._~-]{43,128}$/.test(verifier) &&
			loopback && Number(loopback[1]) <= 65535) {
			return { grant_type: grantType, code, code_verifier: verifier, redirect_uri: redirect };
		}
	}
	return null;
}

function tokenResponse(data) {
	const { access_token, token_type, scope, refresh_token, expires_in } = data;
	if (typeof access_token !== 'string' || !access_token || token_type?.toLowerCase() !== 'bearer') {
		return null;
	}
	const token = { access_token, token_type: 'bearer' };
	if (typeof scope === 'string') token.scope = scope;
	if (typeof refresh_token === 'string' && refresh_token) token.refresh_token = refresh_token;
	if (Number.isSafeInteger(expires_in) && expires_in > 0) token.expires_in = expires_in;
	return token;
}

module.exports = async function exchange(req, res) {
	if (req.method !== 'POST' && req.method !== 'HEAD') {
		res.setHeader('allow', 'HEAD, POST');
		return send(res, 405, { error: 'invalid_request' });
	}

	const clientID = process.env.GATEWAY_GITHUB_OAUTH_CLIENT_ID;
	const clientSecret = process.env.GATEWAY_GITHUB_OAUTH_CLIENT_SECRET;
	if (!clientID || !clientSecret) {
		return send(res, 503, { error: 'temporarily_unavailable' });
	}
	if (req.method === 'HEAD') {
		res.setHeader('x-gateway-github-oauth-client-id', clientID);
		return send(res, 204);
	}
	if (req.headers['content-type']?.split(';', 1)[0] !== 'application/x-www-form-urlencoded') {
		return send(res, 415, { error: 'invalid_request' });
	}

	try {
		const chunks = [];
		let size = 0;
		for await (const chunk of req.iterator({ destroyOnReturn: false })) {
			size += chunk.length;
			if (size > maxBodyBytes) return send(res, 413, { error: 'invalid_request' });
			chunks.push(chunk);
		}

		const input = new URLSearchParams(Buffer.concat(chunks).toString('utf8'));
		const grant = tokenGrant(input);
		if (input.get('client_id') !== clientID || input.has('client_secret') || !grant) {
			return send(res, 400, { error: 'invalid_request' });
		}

		const response = await fetch(githubTokenURL, {
			method: 'POST',
			headers: { accept: 'application/json' },
			body: new URLSearchParams({ ...grant, client_id: clientID, client_secret: clientSecret }),
			redirect: 'error',
			signal: AbortSignal.timeout(8000),
		});
		const data = await response.json();
		if (knownErrors.has(data.error)) {
			return send(res, 400, { error: data.error });
		}
		const token = response.ok && tokenResponse(data);
		if (!token) return send(res, 502, { error: 'temporarily_unavailable' });
		return send(res, 200, token);
	} catch {
		return send(res, 502, { error: 'temporarily_unavailable' });
	}
};
