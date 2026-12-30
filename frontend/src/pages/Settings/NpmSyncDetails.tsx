import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import * as api from "src/api/backend/base";
import { Loading } from "src/components";
import { formatDateTime, intl, T } from "src/locale";

type SyncObject = {
	name: string;
	type: string;
	action: string;
	message: string;
	dryRun: boolean;
	failed: boolean;
	expiresOn: string | null;
	lastCopied: string | null;
};

export type SyncResult = { url: string; objects: SyncObject[] };

const dateLabel = (value: string | null) => (value ? formatDateTime(value, intl.locale) : "");

export function NpmSyncObjects({ results }: { results: SyncResult[] }) {
	const [replica, setReplica] = useState("");
	const [action, setAction] = useState("");
	const [query, setQuery] = useState("");
	const selected = results.find(({ url }) => url === replica) ?? results[0];
	const objects = selected?.objects ?? [];
	const actions = [...new Set(objects.map((object) => object.action))].sort();
	const filter = query.trim().toLowerCase();
	const visible = objects.filter(
		(object) =>
			(!actions.includes(action) || object.action === action) &&
			`${object.name} ${object.type} ${object.message}`.toLowerCase().includes(filter),
	);

	return (
		<>
			<div className="row g-2 mb-3">
				{results.length > 1 && (
					<div className="col-md-4">
						<select
							aria-label={intl.formatMessage({ id: "npm-sync.backup" })}
							className="form-select"
							value={selected?.url}
							onChange={(event) => setReplica(event.target.value)}
						>
							{results.map(({ url }) => (
								<option key={url} value={url}>
									{url}
								</option>
							))}
						</select>
					</div>
				)}
				<div className="col-md-3">
					<select
						aria-label={intl.formatMessage({ id: "column.status" })}
						className="form-select"
						value={actions.includes(action) ? action : ""}
						onChange={(event) => setAction(event.target.value)}
					>
						<option value="">{intl.formatMessage({ id: "npm-sync.all-actions" })}</option>
						{actions.map((value) => (
							<option key={value} value={value}>
								{value}
							</option>
						))}
					</select>
				</div>
				<div className="col-md-4">
					<input
						aria-label={intl.formatMessage({ id: "npm-sync.search-objects" })}
						placeholder={intl.formatMessage({ id: "npm-sync.search-objects" })}
						className="form-control"
						type="search"
						value={query}
						onChange={(event) => setQuery(event.target.value)}
					/>
				</div>
			</div>
			{visible.length === 0 ? (
				<p>
					<T id="npm-sync.objects-empty" />
				</p>
			) : (
				<div className="table-responsive">
					<table className="table table-vcenter">
						<thead>
							<tr>
								<th>
									<T id="npm-sync.object-type" />
								</th>
								<th>
									<T id="column.name" />
								</th>
								<th>
									<T id="column.status" />
								</th>
								<th>
									<T id="column.details" />
								</th>
								<th>
									<T id="column.expires" />
								</th>
								<th>
									<T id="npm-sync.last-copied" />
								</th>
							</tr>
						</thead>
						<tbody>
							{visible.map((object, index) => (
								<tr key={`${object.type}:${object.name}:${index}`}>
									<td>{object.type}</td>
									<td>{object.name}</td>
									<td
										className={
											object.failed || object.action === "error" ? "text-danger" : undefined
										}
									>
										{object.action}
										{object.dryRun && (
											<>
												{" "}
												· <T id="npm-sync.simulated" />
											</>
										)}
									</td>
									<td className="text-break">{object.message}</td>
									<td>{dateLabel(object.expiresOn)}</td>
									<td>{dateLabel(object.lastCopied)}</td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
			)}
		</>
	);
}

type LogEntry = { time: string; level: string; line: string };
const logLevels = ["debug", "info", "warn", "error"];

export function NpmSyncLogs() {
	const [level, setLevel] = useState("info");
	const client = useQueryClient();
	const logs = useQuery<{ entries: LogEntry[] }>({
		queryKey: ["npm-sync-logs", level],
		queryFn: () => api.get({ url: "/npm-sync/logs", params: { level } }),
		refetchInterval: 5000,
	});
	const clear = useMutation({
		mutationFn: () => api.post({ url: "/npm-sync/logs/clear" }),
		onSuccess: () => client.invalidateQueries({ queryKey: ["npm-sync-logs"] }),
	});
	const error = clear.error ?? logs.error;

	return (
		<>
			<div className="d-flex align-items-center gap-2 mb-3">
				<span id="npm-sync-log-level-label">
					<T id="logs.level" />
				</span>
				<select
					aria-labelledby="npm-sync-log-level-label"
					className="form-select w-auto"
					value={level}
					onChange={(event) => setLevel(event.target.value)}
				>
					{logLevels.map((value) => (
						<option key={value} value={value}>
							{value}
						</option>
					))}
				</select>
				<button
					className="btn btn-outline-danger ms-auto"
					type="button"
					disabled={!logs.data || clear.isPending}
					onClick={() => {
						if (window.confirm(intl.formatMessage({ id: "npm-sync.clear-logs-confirm" }))) {
							clear.mutate();
						}
					}}
				>
					<T id="action.clear" />
				</button>
			</div>
			{error && (
				<div className="alert alert-danger" role="alert">
					<T id={error.message} />
				</div>
			)}
			{logs.isLoading && <Loading noLogo />}
			{logs.data &&
				(logs.data.entries.length === 0 ? (
					<p>
						<T id="logs.empty" />
					</p>
				) : (
					<div className="table-responsive">
						<table className="table table-sm">
							<thead>
								<tr>
									<th>
										<T id="npm-sync.log-time" />
									</th>
									<th>
										<T id="logs.level" />
									</th>
									<th>
										<T id="column.details" />
									</th>
								</tr>
							</thead>
							<tbody>
								{logs.data.entries.map((entry, index) => (
									<tr key={`${entry.time}:${index}`}>
										<td className="text-nowrap">{dateLabel(entry.time)}</td>
										<td>{entry.level}</td>
										<td className="text-break font-monospace">{entry.line}</td>
									</tr>
								))}
							</tbody>
						</table>
					</div>
				))}
		</>
	);
}
