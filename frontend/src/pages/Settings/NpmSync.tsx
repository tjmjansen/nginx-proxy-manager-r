import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Tab from "react-bootstrap/Tab";
import Tabs from "react-bootstrap/Tabs";
import * as api from "src/api/backend/base";
import { HasPermission, Loading } from "src/components";
import { formatDateTime, intl, T } from "src/locale";
import { ADMIN, VIEW } from "src/modules/Permissions";
import { NpmSyncLogs, NpmSyncObjects, type SyncResult } from "./NpmSyncDetails";

type NpmSyncStatus = {
	status: "disabled" | "reachable" | "unavailable";
	dashboard: string | null;
	running?: boolean;
	dryRun?: boolean;
	cron?: string | null;
	nextRun?: string | null;
	lastRun?: string | null;
	lastRunOk?: boolean | null;
	instances?: { role: "master" | "backup"; url: string; reachable: boolean }[];
	errors?: { name: string; type: string }[];
	results?: SyncResult[];
};

function NpmSyncPage() {
	const client = useQueryClient();
	const { data, isLoading, error } = useQuery<NpmSyncStatus>({
		queryKey: ["npm-sync"],
		queryFn: () => api.get({ url: "/npm-sync" }),
		refetchInterval: (query) => (query.state.data?.running ? 2000 : 15000),
	});
	const run = useMutation({
		mutationFn: () => api.post({ url: "/npm-sync/run" }),
		onSettled: async () => client.invalidateQueries({ queryKey: ["npm-sync"] }),
	});
	const issues = Array.from(new Set(data?.errors?.map(({ name, type }) => `${type} · ${name}`)));

	return (
		<div className="card mt-4">
			<div className="card-header">
				<h2 className="card-title">
					<T id="npm-sync" />
				</h2>
			</div>
			<div className="card-body">
				<Tabs id="npm-sync-tabs" defaultActiveKey="dashboard" className="mb-3" mountOnEnter unmountOnExit>
					<Tab eventKey="dashboard" title={<T id="dashboard" />}>
						{isLoading && <Loading noLogo />}
						{error && (
							<div className="alert alert-danger" role="alert">
								{error.message}
							</div>
						)}
						{data && (
							<p>
								<T id={`npm-sync.${data.status}`} />
							</p>
						)}
						{data?.dryRun && (
							<p>
								<T id="npm-sync.dry-run" />
							</p>
						)}
						{typeof data?.cron === "string" && (
							<p>
								{data.cron ? (
									<>
										<T id="npm-sync.cron" /> <code>{data.cron}</code>
									</>
								) : (
									<T id="npm-sync.schedule-disabled" />
								)}
							</p>
						)}
						{data?.nextRun && (
							<p>
								<T id="npm-sync.next-run" data={{ date: formatDateTime(data.nextRun, intl.locale) }} />
							</p>
						)}
						{data?.instances && data.instances.length > 0 && (
							<ul>
								{data.instances.map(({ role, url, reachable }) => (
									<li key={url}>
										<T id={`npm-sync.${role}`} /> {url} ·{" "}
										<T id={reachable ? "online" : "offline"} />
									</li>
								))}
							</ul>
						)}
						{data?.lastRun && (
							<p>
								<T id="npm-sync.last-run" data={{ date: formatDateTime(data.lastRun, intl.locale) }} />{" "}
								<T id={data.lastRunOk ? "npm-sync.succeeded" : "npm-sync.failed"} />
							</p>
						)}
						{issues.length > 0 && (
							<ul>
								{issues.map((issue) => (
									<li key={issue}>{issue}</li>
								))}
							</ul>
						)}
						{run.error && (
							<div className="alert alert-danger" role="alert">
								<T id={run.error.message} />
							</div>
						)}
						<div className="d-flex gap-2">
							{data?.status === "reachable" && (
								<button
									className="btn btn-primary"
									type="button"
									disabled={run.isPending || data.running}
									onClick={() => run.mutate()}
								>
									<T id={data.running ? "npm-sync.running" : "npm-sync.run"} />
								</button>
							)}
							{data?.dashboard && (
								<a
									className="btn btn-outline-secondary"
									href={data.dashboard}
									target="_blank"
									rel="noreferrer"
								>
									<T id="npm-sync.open-dashboard" />
								</a>
							)}
						</div>
					</Tab>
					<Tab eventKey="objects" title={<T id="npm-sync.objects" />} disabled={data?.status !== "reachable"}>
						<NpmSyncObjects results={data?.results ?? []} />
					</Tab>
					<Tab eventKey="logs" title={<T id="logs" />} disabled={data?.status !== "reachable"}>
						{data?.status === "reachable" && <NpmSyncLogs />}
					</Tab>
				</Tabs>
			</div>
		</div>
	);
}

export default function NpmSync() {
	return (
		<HasPermission section={ADMIN} permission={VIEW} pageLoading loadingNoLogo>
			<NpmSyncPage />
		</HasPermission>
	);
}
