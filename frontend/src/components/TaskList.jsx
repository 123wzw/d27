import React, { useState, useEffect } from 'react';
import { Table, Tag, Space, Button, Card, Select, Input, Row, Col, Progress, Typography, Tooltip } from 'antd';
import {
  PlayCircleOutlined,
  CheckCircleOutlined,
  CloseCircleOutlined,
  SyncOutlined,
  ReloadOutlined,
  FileTextOutlined,
  EyeOutlined,
  DownloadOutlined,
} from '@ant-design/icons';
import dayjs from 'dayjs';
import { taskAPI } from '../services/api';

const { Title } = Typography;
const { Option } = Select;
const { Search } = Input;

const TaskList = ({ onViewDetail }) => {
  const [tasks, setTasks] = useState([]);
  const [loading, setLoading] = useState(false);
  const [pagination, setPagination] = useState({
    current: 1,
    pageSize: 10,
    total: 0,
  });
  const [filterStatus, setFilterStatus] = useState('');
  const [searchText, setSearchText] = useState('');

  const fetchTasks = async () => {
    setLoading(true);
    try {
      const params = {
        page: pagination.current,
        pageSize: pagination.pageSize,
      };
      if (filterStatus) {
        params.status = filterStatus;
      }

      const data = await taskAPI.listTasks(params);
      setTasks(data.tasks || []);
      setPagination((prev) => ({
        ...prev,
        total: data.totalCount || 0,
      }));
    } catch (error) {
      console.error('Failed to fetch tasks:', error);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchTasks();
  }, [pagination.current, pagination.pageSize, filterStatus]);

  useEffect(() => {
    const interval = setInterval(fetchTasks, 5000);
    return () => clearInterval(interval);
  }, []);

  const getStatusTag = (status) => {
    const statusConfig = {
      PENDING: { color: 'default', icon: <PlayCircleOutlined />, text: '待处理' },
      UPLOADING: { color: 'blue', icon: <SyncOutlined spin />, text: '上传中' },
      QUEUED: { color: 'orange', icon: <SyncOutlined />, text: '排队中' },
      ALIGNING: { color: 'cyan', icon: <SyncOutlined spin />, text: '比对中' },
      VARIANT_CALLING: { color: 'purple', icon: <SyncOutlined spin />, text: '变异检测中' },
      QUALITY_FILTERING: { color: 'magenta', icon: <SyncOutlined spin />, text: '质量过滤中' },
      COMPLETED: { color: 'green', icon: <CheckCircleOutlined />, text: '已完成' },
      FAILED: { color: 'red', icon: <CloseCircleOutlined />, text: '失败' },
    };

    const config = statusConfig[status] || { color: 'default', text: status };
    return (
      <Tag icon={config.icon} color={config.color}>
        {config.text}
      </Tag>
    );
  };

  const handleDownload = async (task) => {
    try {
      const blob = await taskAPI.downloadVCF(task.id);
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `${task.sampleName}_variants.vcf`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      window.URL.revokeObjectURL(url);
    } catch (error) {
      console.error('Failed to download VCF:', error);
    }
  };

  const columns = [
    {
      title: '任务ID',
      dataIndex: 'id',
      key: 'id',
      width: 280,
      ellipsis: true,
      render: (id) => (
        <Tooltip title={id}>
          <code style={{ fontSize: '12px' }}>{id}</code>
        </Tooltip>
      ),
    },
    {
      title: '样本名称',
      dataIndex: 'sampleName',
      key: 'sampleName',
      width: 150,
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 130,
      render: (status) => getStatusTag(status),
    },
    {
      title: '进度',
      dataIndex: 'progressPercent',
      key: 'progressPercent',
      width: 180,
      render: (percent, record) => (
        <Progress
          percent={percent}
          size="small"
          status={
            record.status === 'FAILED'
              ? 'exception'
              : record.status === 'COMPLETED'
              ? 'success'
              : 'active'
          }
        />
      ),
    },
    {
      title: '当前步骤',
      dataIndex: 'currentStep',
      key: 'currentStep',
      width: 200,
      ellipsis: true,
    },
    {
      title: 'SNP数量',
      dataIndex: 'snpCount',
      key: 'snpCount',
      width: 100,
      render: (count) => count || '-',
    },
    {
      title: 'Indel数量',
      dataIndex: 'indelCount',
      key: 'indelCount',
      width: 100,
      render: (count) => count || '-',
    },
    {
      title: '创建时间',
      dataIndex: 'createdAt',
      key: 'createdAt',
      width: 160,
      render: (time) => dayjs(time).format('YYYY-MM-DD HH:mm:ss'),
    },
    {
      title: '操作',
      key: 'actions',
      width: 150,
      fixed: 'right',
      render: (_, record) => (
        <Space>
          <Button
            type="link"
            size="small"
            icon={<EyeOutlined />}
            onClick={() => onViewDetail(record.id)}
          >
            详情
          </Button>
          {record.status === 'COMPLETED' && (
            <Button
              type="link"
              size="small"
              icon={<DownloadOutlined />}
              onClick={() => handleDownload(record)}
            >
              下载
            </Button>
          )}
        </Space>
      ),
    },
  ];

  const stats = [
    {
      title: '总任务数',
      value: pagination.total,
      icon: <FileTextOutlined style={{ fontSize: 24, color: '#1890ff' }} />,
    },
    {
      title: '运行中',
      value: tasks.filter((t) => ['ALIGNING', 'VARIANT_CALLING', 'QUALITY_FILTERING', 'UPLOADING'].includes(t.status)).length,
      icon: <SyncOutlined spin style={{ fontSize: 24, color: '#52c41a' }} />,
    },
    {
      title: '排队中',
      value: tasks.filter((t) => t.status === 'QUEUED').length,
      icon: <PlayCircleOutlined style={{ fontSize: 24, color: '#faad14' }} />,
    },
    {
      title: '已完成',
      value: tasks.filter((t) => t.status === 'COMPLETED').length,
      icon: <CheckCircleOutlined style={{ fontSize: 24, color: '#52c41a' }} />,
    },
  ];

  return (
    <div style={{ padding: '24px' }}>
      <Title level={2} style={{ marginBottom: 24 }}>
        基因测序分析任务管理
      </Title>

      <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
        {stats.map((stat, index) => (
          <Col xs={12} sm={6} key={index}>
            <Card hoverable>
              <div style={{ display: 'flex', alignItems: 'center' }}>
                <div style={{ marginRight: 16 }}>{stat.icon}</div>
                <div>
                  <div style={{ fontSize: 28, fontWeight: 'bold' }}>{stat.value}</div>
                  <div style={{ color: '#666' }}>{stat.title}</div>
                </div>
              </div>
            </Card>
          </Col>
        ))}
      </Row>

      <Card>
        <Row justify="space-between" align="middle" style={{ marginBottom: 16 }}>
          <Col>
            <Space>
              <Select
                placeholder="筛选状态"
                style={{ width: 150 }}
                allowClear
                onChange={setFilterStatus}
              >
                <Option value="PENDING">待处理</Option>
                <Option value="UPLOADING">上传中</Option>
                <Option value="QUEUED">排队中</Option>
                <Option value="ALIGNING">比对中</Option>
                <Option value="VARIANT_CALLING">变异检测中</Option>
                <Option value="QUALITY_FILTERING">质量过滤中</Option>
                <Option value="COMPLETED">已完成</Option>
                <Option value="FAILED">失败</Option>
              </Select>
              <Search
                placeholder="搜索样本名称"
                style={{ width: 250 }}
                enterButton
                onSearch={setSearchText}
              />
            </Space>
          </Col>
          <Col>
            <Button
              icon={<ReloadOutlined />}
              onClick={fetchTasks}
              loading={loading}
            >
              刷新
            </Button>
          </Col>
        </Row>

        <Table
          columns={columns}
          dataSource={tasks}
          rowKey="id"
          loading={loading}
          pagination={{
            ...pagination,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (total) => `共 ${total} 条记录`,
            onChange: (page, pageSize) => {
              setPagination((prev) => ({ ...prev, current: page, pageSize }));
            },
          }}
          scroll={{ x: 1400 }}
        />
      </Card>
    </div>
  );
};

export default TaskList;
