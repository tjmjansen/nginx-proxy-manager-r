/// <reference types="cypress" />

describe('Upstream services', () => {
	let token;
	let servicePath;
	let hostPath;
	const collection = '/api/nginx/upstream-services';

	before(() => {
		cy.resetUsers();
		cy.getToken().then((value) => {
			token = value;
		});
	});

	after(() => {
		if (hostPath) {
			cy.task('backendApiDelete', { token, path: hostPath });
		}
		if (servicePath) {
			cy.task('backendApiDelete', { token, path: servicePath });
		}
	});

	it('links a proxy host to a service and prevents removing the service while it is in use', () => {
		const service = {
			name: 'ntfy',
			scheme: 'http',
			zone_kb: 64,
			connect_timeout: 3,
			retry_on: ['error', 'timeout', 'http_502', 'http_503', 'http_504'],
			servers: [
				{ address: '127.0.0.1', port: 6003, max_fails: 1, fail_timeout: 10, backup: false },
				{ address: '127.0.0.1', port: 6004, max_fails: 1, fail_timeout: 10, backup: true },
			],
		};
		cy.task('backendApiPost', { token, path: collection, data: service }).then(({ id }) => {
			servicePath = `${collection}/${id}`;
			return cy.task('backendApiPost', {
				token,
				path: '/api/nginx/proxy-hosts',
				data: { domain_names: ['upstream-service.example.com'], upstream_service_id: id },
			}).then((host) => {
				hostPath = `/api/nginx/proxy-hosts/${host.id}`;
				expect(host.upstream_service_id).to.equal(id);
				return cy.task('backendApiGet', { token, path: hostPath });
			});
		}).then((host) => {
			expect(host.meta.nginx_online).to.equal(true);
			expect(host.upstream_service.name).to.equal('ntfy');
			return cy.task('backendApiPut', { token, path: servicePath, data: { ...service, name: 'Notifications' } });
		}).then((saved) => {
			expect(saved.name).to.equal('Notifications');
			return cy.task('backendApiDelete', { token, path: servicePath, returnOnError: true });
		}).then(({ error }) => {
			expect(error.code).to.equal(409);
			return cy.task('backendApiPut', {
				token,
				path: hostPath,
				data: {
					upstream_service_id: null,
					forward_host: '127.0.0.1',
					forward_port: 6003,
					forward_scheme: 'http',
				},
			});
		}).then((host) => {
			expect(host.upstream_service_id).to.equal(null);
			expect(host.meta.nginx_online).to.equal(true);
		});
	});
});
