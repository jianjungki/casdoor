import * as React from "react";
import i18next from "i18next";
import {Link, useLocation, useParams} from "react-router-dom";
import {EditableTable} from "@/components/crud/EditableTable";
import {MapTable} from "@/components/crud/MapTable";
import {SelectField} from "@/components/common/SelectField";
import {Input} from "@/components/ui/input";
import {Badge} from "@/components/ui/badge";
import {SimpleEditPage, type EditField} from "@/components/crud/SimpleEditPage";
import {useAccount} from "@/hooks/use-account";
import {useGroupOptions, useOrganizationOptions, useUserNameOptions, useUserOptions} from "@/hooks/use-options";
import {withRemoteSearch} from "@/hooks/use-remote-search";
import * as GroupBackend from "@/backend/GroupBackend";
import * as Setting from "@/lib/setting";
import {isDelegatedAdmin, isDelegatedRootGroup} from "@/ee/lib/delegated-admin";

export default function GroupEditPage() {
  const {organizationName = "", groupName = ""} = useParams();
  const {account} = useAccount();
  const isGroupManager = Setting.isScopedAdmin(account) && !Setting.isLocalAdminUser(account);
  const organizations = useOrganizationOptions();
  // The Organization dropdown decides which users and groups this page offers.
  // It is tracked separately from the URL param because in "add" mode the user
  // can change the organization after the record was created, and the
  // admin-users and parent-group pickers (not just the URL) must follow that
  // selection; otherwise a group in one org would offer the users of another.
  const [owner, setOwner] = React.useState(organizationName);
  const groups = useGroupOptions(owner);
  const userList = useUserOptions(owner);
  const users = useUserNameOptions(owner);
  const managerOptions = React.useMemo(() => withRemoteSearch([{value: "", label: "-"}, ...users], users.search!), [users]);
  // a delegated admin keeps their own top groups where they are and puts the others under the groups they administer
  const delegated = isDelegatedAdmin(account);
  const location = useLocation();
  // the group tree hands over where to return to; kept in a ref because "Save"
  // re-navigates to the saved name and drops the router state
  const backTo = React.useRef<string>((location.state as {backTo?: string} | null)?.backTo ?? "/groups");

  const fields: EditField[] = [
    {
      type: "select",
      name: "owner",
      labelKey: "general:Organization",
      options: () => organizations,
      disabled: () => !Setting.isAdminUser(account),
      // keep the pickers in sync with the organization selected in the form
      onChange: (value, _ctx, updateFields) => {
        updateFields({owner: value});
        setOwner(value);
      },
    },
    {type: "text", name: "name", labelKey: "general:Name", required: true, disabled: (ctx) => isGroupManager || (delegated && ctx.mode !== "add")},
    {type: "text", name: "displayName", labelKey: "general:Display name"},
    {
      type: "select",
      name: "type",
      labelKey: "general:Type",
      options: () => [
        {value: "Virtual", label: i18next.t("group:Virtual")},
        {value: "Physical", label: i18next.t("group:Physical")},
      ],
    },
    {
      type: "select",
      name: "parentId",
      labelKey: "group:Parent group",
      disabled: (ctx) => isGroupManager || (delegated && isDelegatedRootGroup(account, ctx.record.name)),
      options: (ctx) => {
        const parents = groups
          .filter((option) => option.value !== `${ctx.record.owner}/${ctx.record.name}`)
          .map((option) => ({...option, value: option.value.split("/")[1]}));
        if (!delegated) {
          return [{value: ctx.record.owner, label: ctx.record.owner}, ...parents];
        }
        return isDelegatedRootGroup(account, ctx.record.name) ? [{value: ctx.record.parentId, label: ctx.record.parentId}] : parents;
      },
    },
    {
      type: "select",
      name: "manager",
      labelKey: "group:Manager",
      options: () => managerOptions,
    },
    {
      // read-only: membership is edited from the user page, as in the antd frontend
      type: "custom",
      name: "users",
      labelKey: "general:Users",
      render: (ctx) => {
        const users: string[] = ctx.record.users ?? [];
        if (users.length === 0) {
          return <span className="text-sm text-muted-foreground">-</span>;
        }
        return (
          <div className="flex flex-wrap gap-1">
            {users.map((user) => (
              <Link key={user} to={`/users/${user}`}>
                <Badge variant="secondary" className="font-normal hover:bg-secondary/70">{user}</Badge>
              </Link>
            ))}
          </div>
        );
      },
    },
    {
      type: "multiselect",
      name: "adminUsers",
      labelKey: "group:Group admin users",
      options: () => userList,
      creatable: true,
      placeholder: i18next.t("group:Select admin users for this group"),
    },
    {type: "text", name: "contactEmail", labelKey: "general:Email"},
    {type: "number", name: "gidNumber", labelKey: "general:GID number"},
    {
      type: "custom",
      name: "properties",
      labelKey: "user:Properties",
      block: true,
      render: (ctx, update) => (
        <MapTable
          value={ctx.record.properties}
          onChange={(value) => update("properties", value)}
          keyTitle={i18next.t("general:Name")}
          valueTitle={i18next.t("webhook:Value")}
          keyWidth={240}
        />
      ),
    },
    {
      type: "custom",
      name: "radiusReplyAttributes",
      labelKey: "group:RADIUS reply attributes",
      block: true,
      render: (ctx, update) => (
        <EditableTable<any>
          rows={ctx.record.radiusReplyAttributes}
          onChange={(rows) => update("radiusReplyAttributes", rows)}
          newRow={() => ({vendorId: 2636, type: 1, format: "String", value: ""})}
          columns={[
            {
              key: "vendorId",
              title: i18next.t("group:Vendor ID"),
              width: 140,
              render: (row, _i, patch) => <Input type="number" min={0} value={row.vendorId ?? 0} onChange={(e) => patch({vendorId: Number(e.target.value)})} />,
            },
            {
              key: "type",
              title: i18next.t("general:Type"),
              width: 110,
              render: (row, _i, patch) => <Input type="number" min={1} max={255} value={row.type ?? 1} onChange={(e) => patch({type: Number(e.target.value)})} />,
            },
            {
              key: "format",
              title: i18next.t("resource:Format"),
              width: 140,
              render: (row, _i, patch) => (
                <SelectField
                  value={row.format || "String"}
                  onChange={(value) => patch({format: value})}
                  options={[{id: "String", name: "String"}, {id: "Integer", name: "Integer"}]}
                />
              ),
            },
            {
              key: "value",
              title: i18next.t("webhook:Value"),
              render: (row, _i, patch) => <Input value={row.value ?? ""} onChange={(e) => patch({value: e.target.value})} />,
            },
          ]}
        />
      ),
    },
    {type: "switch", name: "isEnabled", labelKey: "general:Is enabled"},
  ];

  return (
    <SimpleEditPage
      titleKey="group:Edit Group"
      backTo={backTo.current}
      deps={[organizationName, groupName]}
      fields={fields}
      fetch={() => GroupBackend.getGroup(organizationName, groupName)}
      add={(record) => GroupBackend.addGroup(record)}
      update={(record) => GroupBackend.updateGroup(organizationName, groupName, record)}
      editUrl={(record) => `/groups/${record.owner}/${record.name}`}
    />
  );
}
