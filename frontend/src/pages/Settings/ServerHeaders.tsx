import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Alert, Form } from "react-bootstrap";
import * as api from "src/api/backend/base";
import { Button, Loading } from "src/components";
import { T } from "src/locale";
import { showObjectSuccess } from "src/notifications";

type Headers = { server: boolean; xServedBy: boolean; xRequestId: boolean; nosniff: boolean };
const endpoint = { url: "/settings/server-headers" };
const queryKey = ["setting", "server-headers"];
const headers = [
	{ field: "xServedBy", label: "X-Served-By", description: "settings.server-headers.served-by" },
	{ field: "server", label: "Server", description: "settings.server-headers.server" },
	{ field: "xRequestId", label: "X-Request-ID", description: "settings.server-headers.request-id" },
	{ field: "nosniff", label: "X-Content-Type-Options: nosniff", description: "settings.server-headers.nosniff" },
] as const;

export default function ServerHeaders() {
	const client = useQueryClient();
	const [draft, setDraft] = useState<Headers | null>(null);
	const { data, isLoading, error } = useQuery<Headers>({
		queryKey,
		queryFn: () => api.get(endpoint),
	});
	const update = useMutation({
		mutationFn: (data: Headers) => api.put({ ...endpoint, data }),
		onSuccess: (saved: Headers) => {
			client.setQueryData(queryKey, saved);
			setDraft(null);
			showObjectSuccess("setting", "saved");
		},
	});
	const values = draft ?? data;

	return (
		<Form
			onSubmit={(event) => {
				event.preventDefault();
				if (draft && !update.isPending) update.mutate(draft);
			}}
		>
			<div className="card-body">
				{isLoading && <Loading noLogo />}
				{(error || update.error) && <Alert variant="danger">{(error ?? update.error)?.message}</Alert>}
				{values &&
					headers.map(({ field, label, description }) => (
						<div className="mb-3" key={field}>
							<Form.Check
								type="switch"
								id={`server-header-${field}`}
								label={label}
								checked={values[field]}
								disabled={update.isPending}
								aria-describedby={`server-header-${field}-description`}
								onChange={(event) => setDraft({ ...values, [field]: event.target.checked })}
							/>
							<p className="text-secondary mb-0" id={`server-header-${field}-description`}>
								<T id={description} />
							</p>
						</div>
					))}
			</div>
			{values && (
				<div className="card-footer bg-transparent d-flex justify-content-end">
					<Button
						type="submit"
						actionType="primary"
						isLoading={update.isPending}
						disabled={!draft || update.isPending}
					>
						<T id="save" />
					</Button>
				</div>
			)}
		</Form>
	);
}
