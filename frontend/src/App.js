import React, { useState } from 'react';
import { Layout, Menu, Button, FloatButton } from 'antd';
import {
  FileTextOutlined,
  PlusOutlined,
  HomeOutlined,
} from '@ant-design/icons';
import TaskList from './components/TaskList';
import TaskDetail from './components/TaskDetail';
import CreateTask from './components/CreateTask';

const { Header, Content, Sider } = Layout;

function App() {
  const [currentView, setCurrentView] = useState('list');
  const [selectedTaskId, setSelectedTaskId] = useState(null);
  const [collapsed, setCollapsed] = useState(false);

  const handleViewDetail = (taskId) => {
    setSelectedTaskId(taskId);
    setCurrentView('detail');
  };

  const handleBackToList = () => {
    setCurrentView('list');
    setSelectedTaskId(null);
  };

  const handleCreateSuccess = () => {
    setCurrentView('list');
  };

  const renderContent = () => {
    switch (currentView) {
      case 'detail':
        return <TaskDetail taskId={selectedTaskId} onBack={handleBackToList} />;
      case 'create':
        return <CreateTask onBack={handleBackToList} onSuccess={handleCreateSuccess} />;
      case 'list':
      default:
        return <TaskList onViewDetail={handleViewDetail} />;
    }
  };

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider
        collapsible
        collapsed={collapsed}
        onCollapse={(value) => setCollapsed(value)}
        theme="dark"
      >
        <div style={{
          height: 64,
          margin: 16,
          background: 'rgba(255, 255, 255, 0.2)',
          borderRadius: 8,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          color: 'white',
          fontSize: collapsed ? 14 : 18,
          fontWeight: 'bold',
        }}>
          {collapsed ? 'Gene' : '基因测序平台'}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[currentView]}
          onClick={({ key }) => {
            if (key === 'create') {
              setCurrentView('create');
            } else {
              handleBackToList();
            }
          }}
          items={[
            {
              key: 'list',
              icon: <HomeOutlined />,
              label: '任务列表',
            },
            {
              key: 'create',
              icon: <PlusOutlined />,
              label: '创建任务',
            },
          ]}
        />
      </Sider>
      <Layout>
        <Header style={{
          padding: '0 24px',
          background: '#fff',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          boxShadow: '0 2px 8px rgba(0,0,0,0.1)',
        }}>
          <div style={{ fontSize: 20, fontWeight: 'bold', color: '#1890ff' }}>
            <FileTextOutlined style={{ marginRight: 8 }} />
            基因测序数据分析系统
          </div>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setCurrentView('create')}
          >
            新建分析任务
          </Button>
        </Header>
        <Content style={{ margin: '0', background: '#f0f2f5', minHeight: 'calc(100vh - 64px)' }}>
          {renderContent()}
        </Content>
      </Layout>

      {currentView !== 'create' && (
        <FloatButton
          icon={<PlusOutlined />}
          type="primary"
          tooltip="创建新任务"
          onClick={() => setCurrentView('create')}
          style={{ right: 24, bottom: 24 }}
        />
      )}
    </Layout>
  );
}

export default App;
