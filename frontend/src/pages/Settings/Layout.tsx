import { NavLink, useMatch } from "react-router-dom";
import { T } from "src/locale";
import DefaultSite from "./DefaultSite";
import ServerHeaders from "./ServerHeaders";
import TlsPolicy from "./TlsPolicy";

export default function Layout() {
	const serverHeaders = useMatch("/settings/server-headers");
	const tlsPolicy = useMatch("/settings/tls");
	const linkClass = "list-group-item list-group-item-action d-flex align-items-center";
	// Taken from https://preview.tabler.io/settings.html
	// Refer to that when updating this content

	return (
		<div className="card mt-4">
			<div className="card-status-top bg-teal" />
			<div className="card-table">
				<div className="card-header">
					<div className="row w-full">
						<h2 className="mt-1 mb-0">
							<T id="settings" />
						</h2>
					</div>
				</div>
				<div className="row g-0">
					<div className="col-12 col-md-3 border-end">
						<div className="card-body mt-0 pt-0">
							<div className="list-group list-group-transparent">
								<NavLink to="/settings" className={linkClass} end>
									<T id="settings.default-site" />
								</NavLink>
								<NavLink to="/settings/server-headers" className={linkClass}>
									<T id="settings.server-headers" />
								</NavLink>
								<NavLink to="/settings/tls" className={linkClass}>
									<T id="settings.tls" />
								</NavLink>
							</div>
						</div>
					</div>
					<div className="col-12 col-md-9 d-flex flex-column">
						{serverHeaders ? <ServerHeaders /> : tlsPolicy ? <TlsPolicy /> : <DefaultSite />}
					</div>
				</div>
			</div>
		</div>
	);
}
