/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * The proxy of the local development.
 *
 * The backend serves the document and the API on the address of the instance.
 * The client is built with the base /vite/, and in development the document
 * asks the browser for /vite/@vite/client and the modules under it. The
 * backend does not proxy those requests, so this proxy sits on the address of
 * the instance and sends /vite/ to the server of Vite and everything else to
 * the backend.
 *
 *   browser :3000 ──┬─ /vite/*  → Vite   :5173
 *                   └─ others   → backend :3001
 *
 * The websocket of the streaming API goes to the backend and the websocket of
 * the HMR goes to Vite, by the same rule.
 */

import http from 'node:http';
import net from 'node:net';

const listenHost = process.env.MIUNO_DEV_HOST ?? '127.0.0.1';
const listenPort = Number(process.env.MIUNO_DEV_PORT ?? 3000);
const backendPort = Number(process.env.MIUNO_BACKEND_PORT ?? 3001);
const vitePort = Number(process.env.MIUNO_VITE_PORT ?? 5173);

function targetPort(url = '/') {
	return url === '/vite' || url.startsWith('/vite/') ? vitePort : backendPort;
}

const server = http.createServer((request, response) => {
	const port = targetPort(request.url);

	// Vite checks the Host header against server.allowedHosts. The browser
	// speaks to the proxy, so the header carries the address of the instance
	// and Vite would refuse it.
	const headers = { ...request.headers };
	if (port === vitePort) headers.host = `127.0.0.1:${vitePort}`;

	const upstream = http.request(
		{
			host: '127.0.0.1',
			port,
			method: request.method,
			path: request.url,
			headers,
		},
		(answer) => {
			response.writeHead(answer.statusCode ?? 502, answer.headers);
			answer.pipe(response);
		},
	);

	upstream.on('error', (error) => {
		if (response.headersSent) {
			response.destroy(error);
			return;
		}
		response.writeHead(502, { 'content-type': 'text/plain; charset=utf-8' });
		response.end(`dev proxy: ${error.message}\n`);
	});

	request.pipe(upstream);
});

server.on('upgrade', (request, socket, head) => {
	const port = targetPort(request.url);
	const upstream = net.connect(port, '127.0.0.1', () => {
		const lines = [`${request.method} ${request.url} HTTP/${request.httpVersion}`];
		for (let i = 0; i < request.rawHeaders.length; i += 2) {
			lines.push(`${request.rawHeaders[i]}: ${request.rawHeaders[i + 1]}`);
		}
		upstream.write(`${lines.join('\r\n')}\r\n\r\n`);
		if (head.length > 0) upstream.write(head);
		socket.pipe(upstream).pipe(socket);
	});
	upstream.on('error', () => socket.destroy());
	socket.on('error', () => upstream.destroy());
});

server.listen(listenPort, listenHost, () => {
	console.log(`dev proxy: http://${listenHost}:${listenPort} -> backend :${backendPort}, vite :${vitePort}`);
});
