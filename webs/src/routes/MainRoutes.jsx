import { lazy } from 'react';
import { Navigate, useLocation } from 'react-router-dom';

// project imports
import MainLayout from 'layout/MainLayout';
import Loadable from 'ui-component/Loadable';
import AuthGuard from 'auth/AuthGuard';

// dashboard routing
const DashboardDefault = Loadable(lazy(() => import('views/dashboard/Default')));
const NodeMapPage = Loadable(lazy(() => import('views/dashboard/NodeMap')));

// views routing
const NodeList = Loadable(lazy(() => import('views/nodes')));
const SubscriptionList = Loadable(lazy(() => import('views/subscriptions')));
const RuleProvidersPage = Loadable(lazy(() => import('views/rule-providers')));
const TemplateList = Loadable(lazy(() => import('views/templates')));
const ScriptList = Loadable(lazy(() => import('views/scripts')));
const AccessKeyList = Loadable(lazy(() => import('views/accesskeys')));
const MCPConsent = Loadable(lazy(() => import('views/accesskeys/MCPConsent')));
const UserSettings = Loadable(lazy(() => import('views/settings')));
const SystemMonitor = Loadable(lazy(() => import('views/monitor')));
const SystemUpdates = Loadable(lazy(() => import('views/system-updates')));
const TagList = Loadable(lazy(() => import('views/tags')));
const TaskList = Loadable(lazy(() => import('views/tasks')));
const HostList = Loadable(lazy(() => import('views/hosts')));
const CountryRulesPage = Loadable(lazy(() => import('views/country-rules')));
const WebhookList = Loadable(lazy(() => import('views/webhooks')));
const AirportList = Loadable(lazy(() => import('views/airports')));
const NodeCheckList = Loadable(lazy(() => import('views/node-check')));
const ProxyGatewayPage = Loadable(lazy(() => import('views/socks5')));

function ProxyGatewayBookmark() {
  const { search, hash } = useLocation();
  return <Navigate to={{ pathname: '/system/proxy-gateway', search, hash }} replace />;
}
// ==============================|| MAIN ROUTING ||==============================  //

const MainRoutes = {
  path: '/',
  element: (
    <AuthGuard>
      <MainLayout />
    </AuthGuard>
  ),
  children: [
    {
      path: '/',
      element: <Navigate to="/dashboard/default" replace />
    },
    {
      path: 'dashboard',
      children: [
        {
          index: true,
          element: <Navigate to="/dashboard/default" replace />
        },
        {
          path: 'default',
          element: <DashboardDefault />
        },
        {
          path: 'map',
          element: <NodeMapPage />
        }
      ]
    },
    {
      path: 'subscription',
      children: [
        {
          path: 'nodes',
          element: <NodeList />
        },
        {
          path: 'node-check',
          element: <NodeCheckList />
        },
        {
          path: 'subs',
          element: <SubscriptionList />
        },
        {
          path: 'rule-providers',
          element: <RuleProvidersPage />
        },
        {
          path: 'templates',
          element: <TemplateList />
        },
        {
          path: 'tags',
          element: <TagList />
        },
        {
          path: 'airports',
          element: <AirportList />
        }
      ]
    },
    {
      path: 'script',
      element: <ScriptList />
    },
    {
      path: 'accesskey',
      element: <AccessKeyList />
    },
    {
      path: 'accesskey/mcp/consent',
      element: <MCPConsent />
    },
    {
      path: 'settings',
      element: <Navigate to="/system/settings" replace />
    },
    {
      path: 'system',
      children: [
        {
          path: 'settings',
          element: <UserSettings />
        },
        {
          path: 'monitor',
          element: <SystemMonitor />
        },
        {
          path: 'updates',
          element: <SystemUpdates />
        },
        {
          path: 'tasks',
          element: <TaskList />
        },
        {
          path: 'hosts',
          element: <HostList />
        },
        {
          path: 'country-rules',
          element: <CountryRulesPage />
        },
        {
          path: 'webhooks',
          element: <WebhookList />
        },
        {
          path: 'socks5',
          element: <ProxyGatewayBookmark />
        },
        {
          path: 'proxy-gateway',
          element: <ProxyGatewayPage />
        }
      ]
    }
  ]
};

export default MainRoutes;
