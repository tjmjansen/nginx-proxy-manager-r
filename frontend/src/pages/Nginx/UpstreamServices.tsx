import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import {
	deleteUpstreamService,
	getUpstreamServices,
	saveUpstreamService,
	type UpstreamServer,
	type UpstreamServiceInput,
	upstreamServicesKey,
} from "src/api/backend/upstreamServices";
import { HasPermission, Loading } from "src/components";
import { intl, T } from "src/locale";
import { ADMIN, VIEW } from "src/modules/Permissions";

const retryOptions = ["error", "timeout", "http_502", "http_503", "http_504"];
const newServer = (): UpstreamServer => ({ address: "", port: 80, maxFails: 1, failTimeout: 10, backup: false });
const newService = (): UpstreamServiceInput => ({
	name: "",
	scheme: "http",
	zoneKb: 64,
	connectTimeout: 3,
	retryOn: retryOptions,
	servers: [newServer()],
});

type Selection = { id?: string; data: UpstreamServiceInput };

function UpstreamServicesPage() {
	const client = useQueryClient();
	const services = useQuery({ queryKey: upstreamServicesKey, queryFn: getUpstreamServices });
	const [selection, setSelection] = useState<Selection | null>(null);
	const save = useMutation({
		mutationFn: ({ id, data }: Selection) => saveUpstreamService(data, id),
		onSuccess: async () => {
			await Promise.all([
				client.invalidateQueries({ queryKey: upstreamServicesKey }),
				client.invalidateQueries({ queryKey: ["proxy-hosts"] }),
				client.invalidateQueries({ queryKey: ["proxy-host"] }),
			]);
			setSelection(null);
		},
	});
	const remove = useMutation({
		mutationFn: deleteUpstreamService,
		onSuccess: async () => client.invalidateQueries({ queryKey: upstreamServicesKey }),
	});
	const busy = save.isPending || remove.isPending;
	const error = services.error ?? save.error ?? remove.error;

	function select(next: Selection | null) {
		save.reset();
		remove.reset();
		setSelection(next);
	}

	function submit(event: FormEvent<HTMLFormElement>) {
		event.preventDefault();
		if (selection) {
			save.mutate(selection);
		}
	}

	const form = selection?.data;
	function update(patch: Partial<UpstreamServiceInput>) {
		setSelection((current) => current && { ...current, data: { ...current.data, ...patch } });
	}

	return (
		<div className="card mt-4">
			<div className="card-header justify-content-between">
				<h2 className="card-title">
					<T id="upstream-services" />
				</h2>
				{!form && (
					<button
						type="button"
						className="btn btn-primary"
						onClick={() => select({ data: newService() })}
						disabled={busy}
					>
						<T id="upstream.add" />
					</button>
				)}
			</div>
			<div className="card-body">
				{error && (
					<div className="alert alert-danger" role="alert">
						{error.message}
					</div>
				)}
				{services.isLoading && <Loading noLogo />}
				{form ? (
					<form onSubmit={submit}>
						<fieldset disabled={busy}>
							<div className="row g-2">
								<label className="col-md-5 form-label">
									<T id="column.name" />
									<input
										className="form-control"
										value={form.name}
										required
										maxLength={100}
										onChange={(e) => update({ name: e.target.value })}
									/>
								</label>
								<label className="col-md-2 form-label">
									<T id="host.forward-scheme" />
									<select
										className="form-select"
										value={form.scheme}
										onChange={(e) =>
											update({ scheme: e.target.value === "https" ? "https" : "http" })
										}
									>
										<option value="http">HTTP</option>
										<option value="https">HTTPS</option>
									</select>
								</label>
								<label className="col-md-2 form-label">
									<T id="upstream.zone" />
									<input
										className="form-control"
										type="number"
										min={64}
										max={4096}
										required
										value={form.zoneKb || ""}
										onChange={(e) => update({ zoneKb: Number(e.target.value) })}
									/>
								</label>
								<label className="col-md-3 form-label">
									<T id="upstream.connect-timeout" />
									<input
										className="form-control"
										type="number"
										min={1}
										max={75}
										required
										value={form.connectTimeout || ""}
										onChange={(e) => update({ connectTimeout: Number(e.target.value) })}
									/>
								</label>
							</div>
							<fieldset className="mt-3">
								<legend className="form-label">
									<T id="upstream.retry-on" />
								</legend>
								{retryOptions.map((option) => (
									<label className="form-check form-check-inline" key={option}>
										<input
											className="form-check-input"
											type="checkbox"
											checked={form.retryOn.includes(option)}
											onChange={(e) =>
												update({
													retryOn: e.target.checked
														? [...form.retryOn, option]
														: form.retryOn.filter((value) => value !== option),
												})
											}
										/>
										{option.startsWith("http_") ? (
											`HTTP ${option.slice(5)}`
										) : (
											<T id={`upstream.retry-${option}`} />
										)}
									</label>
								))}
							</fieldset>
							<fieldset className="mt-3">
								<legend className="form-label">
									<T id="upstream.servers" />
								</legend>
								{form.servers.map((server, index) => {
									const servers = form.servers;
									function edit(patch: Partial<UpstreamServer>) {
										update({
											servers: servers.map((row, i) =>
												i === index ? { ...row, ...patch } : row,
											),
										});
									}
									return (
										<div className="row g-2 mb-2 align-items-center" key={index}>
											<label className="col-md-3 form-label">
												<T id="upstream.address" />
												<input
													className="form-control"
													value={server.address}
													maxLength={253}
													required
													onChange={(e) => edit({ address: e.target.value })}
												/>
											</label>
											<label className="col-md-2 form-label">
												<T id="host.forward-port" />
												<input
													className="form-control"
													type="number"
													min={1}
													max={65535}
													value={server.port || ""}
													required
													onChange={(e) => edit({ port: Number(e.target.value) })}
												/>
											</label>
											<label className="col-md-2 form-label">
												<T id="upstream.max-fails" />
												<input
													className="form-control"
													type="number"
													min={0}
													max={100}
													value={server.maxFails}
													required
													onChange={(e) => edit({ maxFails: Number(e.target.value) })}
												/>
											</label>
											<label className="col-md-2 form-label">
												<T id="upstream.fail-timeout" />
												<input
													className="form-control"
													type="number"
													min={1}
													max={3600}
													value={server.failTimeout || ""}
													required
													onChange={(e) => edit({ failTimeout: Number(e.target.value) })}
												/>
											</label>
											<label className="col-md-1">
												<input
													className="form-check-input me-1"
													type="checkbox"
													checked={server.backup}
													onChange={(e) => edit({ backup: e.target.checked })}
												/>
												<T id="upstream.backup" />
											</label>
											<div className="col-md-2">
												<button
													className="btn btn-outline-danger"
													type="button"
													disabled={servers.length < 2}
													onClick={() =>
														update({ servers: servers.filter((_, i) => i !== index) })
													}
												>
													<T id="action.delete" />
												</button>
											</div>
										</div>
									);
								})}
								<button
									className="btn btn-outline-secondary"
									type="button"
									disabled={form.servers.length >= 50}
									onClick={() => update({ servers: [...form.servers, newServer()] })}
								>
									<T id="upstream.add-server" />
								</button>
							</fieldset>
							<div className="d-flex gap-2 mt-4">
								<button className="btn btn-primary" type="submit">
									<T id="save" />
								</button>
								<button
									className="btn btn-outline-secondary"
									type="button"
									onClick={() => select(null)}
								>
									<T id="cancel" />
								</button>
							</div>
						</fieldset>
					</form>
				) : services.data?.length ? (
					<div className="table-responsive">
						<table className="table">
							<thead>
								<tr>
									<th>
										<T id="column.name" />
									</th>
									<th>
										<T id="upstream.servers" />
									</th>
									<th />
								</tr>
							</thead>
							<tbody>
								{services.data.map(({ id, ...data }) => (
									<tr key={id}>
										<td>{data.name}</td>
										<td>
											{data.servers
												.map(
													({ address, port }) =>
														`${address.includes(":") ? `[${address}]` : address}:${port}`,
												)
												.join(", ")}
										</td>
										<td className="text-end">
											<button
												className="btn btn-outline-secondary btn-sm me-2"
												type="button"
												disabled={busy}
												onClick={() => select({ id, data })}
											>
												<T id="action.edit" />
											</button>
											<button
												className="btn btn-outline-danger btn-sm"
												type="button"
												disabled={busy}
												onClick={() => {
													const message = intl.formatMessage(
														{ id: "upstream.delete-confirm" },
														{ name: data.name },
													);
													if (window.confirm(message)) {
														remove.mutate(id);
													}
												}}
											>
												<T id="action.delete" />
											</button>
										</td>
									</tr>
								))}
							</tbody>
						</table>
					</div>
				) : (
					services.isSuccess && <T id="upstream.empty" />
				)}
			</div>
		</div>
	);
}

export default function UpstreamServices() {
	return (
		<HasPermission section={ADMIN} permission={VIEW} pageLoading loadingNoLogo>
			<UpstreamServicesPage />
		</HasPermission>
	);
}
