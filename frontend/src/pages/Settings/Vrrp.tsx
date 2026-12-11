import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import * as api from "src/api/backend/base";
import { HasPermission, Loading } from "src/components";
import { T } from "src/locale";
import { ADMIN, VIEW } from "src/modules/Permissions";

type VrrpStatus =
	| { status: "disabled" | "unavailable"; maintenance?: boolean }
	| {
			status: "ready";
			role: "MASTER" | "BACKUP" | "FAULT" | "STOP" | "DELETED";
			maintenance: boolean;
			priority: number | null;
			effectivePriority: number | null;
			basePriority: number;
	  };

function VrrpControls() {
	const queryClient = useQueryClient();
	const [draft, setDraft] = useState<string | null>(null);
	const { data, isLoading, isError } = useQuery<VrrpStatus>({
		queryKey: ["vrrp"],
		queryFn: () => api.get({ url: "/vrrp" }),
		refetchInterval: (query) => (query.state.data?.status === "disabled" ? false : 2000),
		retry: false,
	});
	const update = useMutation({
		mutationFn: (data: { maintenance: boolean } | { priority: number }) =>
			api.put({ url: "maintenance" in data ? "/vrrp/maintenance" : "/vrrp/priority", data }),
		onSuccess: async () => {
			await queryClient.invalidateQueries({ queryKey: ["vrrp"] });
			setDraft(null);
		},
	});
	const current = !isError && data?.status === "ready" ? data : null;
	const maintenance = data?.maintenance === true;
	const priority = maintenance ? "" : (draft ?? current?.priority?.toString() ?? "");
	const nextPriority = Number(priority);
	const canChangePriority = !maintenance && (current?.role === "MASTER" || current?.role === "BACKUP");

	return (
		<div className="card-body">
			{isLoading && <Loading noLogo />}
			{data?.status === "disabled" && !isError && (
				<p>
					<T id="vrrp.disabled" />
				</p>
			)}
			{(isError || data?.status === "unavailable") && (
				<p>
					<T id="vrrp.unavailable" />
				</p>
			)}
			{current && (
				<dl>
					<dt>
						<T id="vrrp.local-role" />
					</dt>
					<dd role="status">{current.role}</dd>
					{!maintenance && current.effectivePriority !== null && (
						<>
							<dt>
								<T id="vrrp.effective-priority" />
							</dt>
							<dd>{current.effectivePriority}</dd>
						</>
					)}
					<dt>
						<T id="vrrp.base-priority" />
					</dt>
					<dd>{current.basePriority}</dd>
				</dl>
			)}
			{maintenance && (
				<p role="status">
					<T id="vrrp.maintenance-active" />
				</p>
			)}
			{update.error && (
				<div className="alert alert-danger" role="alert">
					<T id={update.error.message} />
				</div>
			)}
			{current && (
				<form
					className="mb-3"
					onSubmit={(event) => {
						event.preventDefault();
						if (canChangePriority && !update.isPending) {
							update.mutate({ priority: nextPriority });
						}
					}}
				>
					<label className="form-label" htmlFor="vrrp-priority">
						<T id="vrrp.new-priority" />
					</label>
					<input
						id="vrrp-priority"
						className="form-control w-auto mb-2"
						type="number"
						min={1}
						max={254}
						step={1}
						required
						value={priority}
						disabled={!canChangePriority || update.isPending}
						onChange={(event) => setDraft(event.target.value)}
					/>
					<div className="d-flex flex-wrap gap-2">
						<button
							className="btn btn-primary"
							type="submit"
							disabled={!canChangePriority || update.isPending || nextPriority === current.priority}
						>
							<T id="vrrp.apply-priority" />
						</button>
						<button
							className="btn btn-outline-secondary"
							type="button"
							disabled={!canChangePriority || update.isPending || current.priority === current.basePriority}
							onClick={() => update.mutate({ priority: current.basePriority })}
						>
							<T id="vrrp.reset-priority" />
						</button>
					</div>
				</form>
			)}
			{(current || maintenance) && (
				<button
					className={maintenance ? "btn btn-primary" : "btn btn-outline-danger"}
					type="button"
					disabled={update.isPending || isError}
					onClick={() => update.mutate({ maintenance: !maintenance })}
				>
					<T id={maintenance ? "vrrp.enable-node" : "vrrp.disable-node"} />
				</button>
			)}
		</div>
	);
}

export default function Vrrp() {
	return (
		<HasPermission section={ADMIN} permission={VIEW} pageLoading loadingNoLogo>
			<div className="card mt-4">
				<div className="card-header">
					<h2 className="card-title">
						<T id="carp" />
					</h2>
				</div>
				<VrrpControls />
			</div>
		</HasPermission>
	);
}
