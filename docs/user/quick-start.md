[简体中文](quick-start.zh-CN.md) | English

[Guide index](README.en.md)

# From importing nodes to connecting a client

This guide creates a **Daily subscription** that a Clash / Mihomo client can download and refresh. Sign in to your deployed SublinkPro instance, change the default password, and have at least one working node or an upstream provider subscription URL ready. [Installation guide](installation.md)

```mermaid
flowchart TD
    A["Provider subscription URL"] --> C["Check nodes"]
    B["Manually added nodes"] --> C
    C --> D["Select nodes, filters, and template"]
    D --> E["Create a share link"]
    E --> F["Import, refresh, and connect"]
```

## 1. Import nodes

The screenshots show the Simplified Chinese interface in dark mode with example addresses and links.

### From a provider subscription URL

1. Open **Airport → Add Airport**. Enter a name such as `Example provider` and the **Subscription URL** from your provider. You can also set a **Node group** for batch checks and dynamic selection later.
2. Save, then click **Pull now** in the provider's actions. To fetch updates automatically, edit the provider, enable scheduled updates, and choose an interval or a Cron schedule.
3. When the fetch completes, click **View nodes** and confirm the nodes appear in **Node Management**. [Provider import, request settings, and updates](features/airport.md)

[![Add Airport dialog with an example provider name, subscription URL, and node group](../images/quick-start/airport-import.png)](../images/quick-start/airport-import.png)

### From individual node links

1. Open **Node → Add node** and paste your share links in **Node link**, one per line. These may start with `ss://` or `vless://`, for example. You can also paste Clash / Mihomo YAML containing `proxies:`.
2. Optionally set a **Group** or **Tags**. For example, use a `Self-hosted` group for nodes you run yourself. Confirm, check the import result, and find the new nodes in the list.

[![Add node dialog with one example link per line and the group field set to Self-hosted](../images/quick-start/manual-import.png)](../images/quick-start/manual-import.png)

## 2. Check nodes and set up automatic jobs

### Create a plan and run it once

1. Open **Detection center → Detection plans → New plan** and create a plan called `Connectivity`. **Connectivity and latency** is enabled. Enable **Download speed** before setting a minimum speed filter. Enable the corresponding checks if you plan to filter by exit location, IP quality, AI availability, or streaming access. Download tests consume node traffic.
2. Save and click **Run** on the plan, then select the nodes to check. Review its result in **Tasks**, then open **Node Management** and confirm that working nodes have latency readings. Open a node's details for the results of any additional checks.

[![New plan dialog with the Connectivity plan name and the connectivity and latency module selected](../images/quick-start/detection-plan.png)](../images/quick-start/detection-plan.png)

### Create an automatic job

1. Open **Detection center → Automatic jobs → New job**. Enter a name and select `Connectivity` and **Scheduled**. Set the scope to **All nodes** or select airports, groups, or tags. Set a daily schedule, for example `30 5 * * *` for 05:30 in the server time zone shown in the dialog. Save and enable the job. Click **Run** on the job to try it immediately.
2. To run checks after each successful provider refresh, choose **After airport update** and restrict the job to that airport. You can also configure the after-update check in the airport editor. Use one of these methods per airport. [Detection center and job triggers](features/unlock-check.md#detection-center)

[![New job dialog showing the Connectivity plan scheduled to check all nodes every day at 05:30](../images/quick-start/detection-job.png)](../images/quick-start/detection-job.png)

## 3. Create a subscription and filter its nodes

Open **Subscriptions → Add subscription**. Under **Basic Settings**, name it `Daily subscription`. Expand **Node Selection** and choose how to populate it.

| Selection mode | When to use it |
| --- | --- |
| **Manual node selection** | Keep a fixed set of working nodes. Check them in the available list and move them to the selected list. |
| **Dynamic groups or airports** | Select `Example provider` to use its current nodes each time the subscription is generated. You can also select a node group such as `Self-hosted` to include nodes added to that group later. |
| **Mixed mode** | Follow updates to `Example provider` and include a hand-picked backup node. |

[![Daily subscription with a dynamic airport selected and the Clash and Surge template fields visible](../images/quick-start/subscription-selection.png)](../images/quick-start/subscription-selection.png)

Click **Preview nodes** to confirm that the selection is populated, then expand **Node Filter** if needed. Preview after each change to see which rule affects the result.

| What to keep | What to set |
| --- | --- |
| Nodes with acceptable latency and speed | Set maximum latency and minimum speed under **Node Filter**, for example `300 ms` and `1 MB/s`. Run the corresponding checks first, since nodes with missing results may be filtered out. |
| Specific regions, purposes, or protocols | Use the country, tag, or protocol allowlists and blocklists. For example, a country allowlist of `HK` and `JP` uses the country code saved on each node. |
| Nodes without notice or status text in their names | Add a text rule to the node name blocklist, for example `Traffic remaining`. |
| Nodes that meet service or exit IP requirements | Set unlock rules, maximum fraud score, quality status, residential status, or IP type. Enable the checks that supply this data first. |

Use **Node Deduplication** and **Node Name Processing** to refine the preview, or use **Sort** in the list after saving. Airport processing rules apply when nodes are fetched and stored. Subscription filters apply whenever the subscription is generated. [Node selection and naming variables](features/subscription-share.md#node-selection-sources)

[![Node Filter with maximum latency of 300 ms, minimum speed of 1 MB/s, HK and JP in the country allowlist, and Preview nodes at the bottom](../images/quick-start/subscription-filters.png)](../images/quick-start/subscription-filters.png)

## 4. Choose a client template and save

1. Return to **Basic Settings**. For this Clash / Mihomo example, choose the bundled `clash.yaml` under **Clash Template** to generate YAML with proxy groups and routing rules. For Surge, select `surge.conf` under **Surge Template**. **V2Ray** and **URI** outputs are node link lists.
2. To customize routing or proxy groups, open **Templates → Add template**. Enter a filename, choose the appropriate **Category**, paste the client configuration, and save it. Return to **Basic Settings** in the subscription and select your new template. If it references remote rule sets, check that the client can download them. [Rule providers](features/rule-providers.md) · [Template editing](features/template-ai.md)
3. Click **Preview nodes** again and confirm there is at least one node that passed your connectivity check. Confirm to save.

[![Add template dialog with a Clash template that uses __ALL_PROXIES__ to populate a proxy group with the subscription nodes](../images/quick-start/custom-template.png)](../images/quick-start/custom-template.png)

## 5. Copy a share link

1. Find `Daily subscription` in **Subscriptions** and open **Share management**. A new subscription includes a default share for your first test. To give someone their own link, click **Add Single** and configure a name, expiration policy, and device limit.
2. Open the share card and copy the complete URL for the recipient's client. Choose **Mihomo** or **Clash** for this example, **Surge** for Surge, or **V2Ray** for a client that accepts a V2Ray node list. Mobile clients that support importing subscription URLs can also scan the QR code for that format.
3. Check that the client can reach the hostname, port, and `/c/` path. If the link uses `localhost` or an address outside the client network, open **Settings → Subscription address** and enter the reachable instance address, for example `https://sub.example.com`. Save and copy the link again. If you use a reverse proxy, route `/c/` at the root to SublinkPro.

The share link contains a token that grants access to the subscription. Send it only to the intended recipient. With a device limit enabled, the client must send `X-HWID`. For a first test, you can use the default unlimited device setting. [Sharing, device limits, and output formats](features/subscription-share.md)

[![Share dialog listing sample Mihomo, Clash, Surge, and V2Ray links with QR code and copy buttons](../images/quick-start/share-links.png)](../images/quick-start/share-links.png)

## 6. Import and verify on the client

1. In a Clash / Mihomo client, open its profiles or subscriptions page, choose to add a profile from a URL, and paste the share link. Save and refresh manually once. Confirm that the client reports a successful update.
2. Activate the downloaded profile, select a working node in a proxy group, enable the client's proxy, and open a destination site. If the client has a connection log, check that the request used the selected node. Once **the profile refreshes, the nodes appear, and traffic flows through the selected node**, you can deliver a link in the same format to the recipient.
3. After the next provider update, a dynamic subscription uses the current nodes when the client refreshes. The subscription's **Update Interval (Hours)** is used by clients that support it. Provider fetches and node checks follow the schedules set in steps 1 and 2.

| If you see this | Check this first |
| --- | --- |
| The node list is empty | Review the provider fetch or manual import result. For a failed fetch, open **Tasks** to see the error. |
| The preview has zero nodes | Confirm the selected airports, groups, or manual selection contain nodes. Relax latency, speed, location, or unlock filters, then reapply them one at a time after checking the results. |
| The client cannot download the link or gets `403` | Check that it can reach the hostname and `/c/`. Check whether the share is disabled or expired, and verify the device limit, available slots, and `X-HWID` setting. |
| The download succeeds, but import fails or nodes are missing | Check the requested format, template category, and protocols your client supports. Try a bundled template and one compatible node before restoring your custom rules. |
| The profile imports, but sites are unreachable | Activate the profile, select a node in a proxy group, and use your client's connection test from the device that will use the subscription. |

Recipients only need the first two steps in this section. Send them the link for their client, along with where to enable `X-HWID` if the share has a device limit.
