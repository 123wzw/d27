import React, { useState, useEffect } from 'react';
import {
  Card,
  Descriptions,
  Progress,
  Tag,
  Button,
  Space,
  Divider,
  Result,
  Alert,
  Row,
  Col,
  Statistic,
  Timeline,
  Typography,
  Tooltip,
  Table,
  Badge,
} from 'antd';
import {
  ArrowLeftOutlined,
  DownloadOutlined,
  CheckCircleOutlined,
  SyncOutlined,
  FileTextOutlined,
  DnaOutlined,
  ExperimentOutlined,
  CloudUploadOutlined,
  WarningOutlined,
  SafetyOutlined,
} from '@ant-design/icons';
import dayjs from 'dayjs';
import { taskAPI } from '../services/api';

const { Title } = Typography;

const TaskDetail = ({ taskId, onBack }) => {
  const [task, setTask] = useState(null);
  const [loading, setLoading] = useState(false);

  const fetchTaskDetail = async () => {
    if (!taskId) return;

    setLoading(true);
    try {
      const data = await taskAPI.getTask(taskId);
      setTask(data);
    } catch (error) {
      console.error('Failed to fetch task detail:', error);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchTaskDetail();
  }, [taskId]);

  useEffect(() => {
    if (task && ['ALIGNING', 'VARIANT_CALLING', 'QUALITY_FILTERING', 'UPLOADING', 'QUEUED'].includes(task.status)) {
      const interval = setInterval(fetchTaskDetail, 2000);
      return () => clearInterval(interval);
    }
  }, [task]);

  const handleDownload = async () => {
    try {
      const blob = await taskAPI.downloadVCF(taskId);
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

  const getStatusTag = (status) => {
    const statusConfig = {
      PENDING: { color: 'default', icon: <FileTextOutlined />, text: '待处理' },
      UPLOADING: { color: 'blue', icon: <CloudUploadOutlined />, text: '上传中' },
      QUEUED: { color: 'orange', icon: <SyncOutlined />, text: '排队中' },
      ALIGNING: { color: 'cyan', icon: <DnaOutlined />, text: '比对中' },
      VARIANT_CALLING: { color: 'purple', icon: <ExperimentOutlined />, text: '变异检测中' },
      QUALITY_FILTERING: { color: 'magenta', icon: <WarningOutlined />, text: '质量过滤中' },
      COMPLETED: { color: 'green', icon: <CheckCircleOutlined />, text: '已完成' },
      FAILED: { color: 'red', icon: <CheckCircleOutlined />, text: '失败' },
    };

    const config = statusConfig[status] || { color: 'default', text: status };
    return (
      <Tag icon={config.icon} color={config.color} style={{ fontSize: '16px', padding: '4px 12px' }}>
        {config.text}
      </Tag>
    );
  };

  const getTimelineItems = () => {
    const items = [];

    items.push({
      color: 'green',
      children: '任务创建',
      datetime: task ? dayjs(task.createdAt).format('YYYY-MM-DD HH:mm:ss') : '',
    });

    if (task && task.status !== 'PENDING') {
      items.push({
        color: 'blue',
        children: 'FASTQ文件上传',
        datetime: task.status === 'UPLOADING' ? '进行中...' : '已完成',
      });
    }

    if (task && ['QUEUED', 'ALIGNING', 'VARIANT_CALLING', 'COMPLETED', 'FAILED'].includes(task.status)) {
      items.push({
        color: 'orange',
        children: '任务排队',
        datetime: task.status === 'QUEUED' ? '进行中...' : '已完成',
      });
    }

    if (task && ['ALIGNING', 'VARIANT_CALLING', 'COMPLETED', 'FAILED'].includes(task.status)) {
      items.push({
        color: 'cyan',
        children: '序列比对 (BWA)',
        datetime: task.status === 'ALIGNING' ? '进行中...' : '已完成',
      });
    }

    if (task && ['VARIANT_CALLING', 'QUALITY_FILTERING', 'COMPLETED', 'FAILED'].includes(task.status)) {
      items.push({
        color: 'purple',
        children: '变异检测 (GATK)',
        datetime: task.status === 'VARIANT_CALLING' ? '进行中...' : '已完成',
      });
    }

    if (task && ['QUALITY_FILTERING', 'COMPLETED', 'FAILED'].includes(task.status)) {
      items.push({
        color: 'magenta',
        children: '质量过滤 (GATK VariantFiltration)',
        datetime: task.status === 'QUALITY_FILTERING' ? '进行中...' : '已完成',
      });
    }

    if (task && task.status === 'COMPLETED') {
      items.push({
        color: 'green',
        children: '分析完成',
        datetime: dayjs(task.completedAt).format('YYYY-MM-DD HH:mm:ss'),
      });
    }

    if (task && task.status === 'FAILED') {
      items.push({
        color: 'red',
        children: `分析失败: ${task.errorMessage || '未知错误'}`,
        datetime: '',
      });
    }

    return items;
  };

  if (!task) {
    return <div>加载中...</div>;
  }

  return (
    <div style={{ padding: '24px' }}>
      <Button
        icon={<ArrowLeftOutlined />}
        onClick={onBack}
        style={{ marginBottom: 16 }}
      >
        返回任务列表
      </Button>

      <Card>
        <Space direction="vertical" style={{ width: '100%' }} size="large">
          <div>
            <Title level={3} style={{ marginBottom: 16 }}>
              任务详情
            </Title>
            <Descriptions bordered column={2}>
              <Descriptions.Item label="任务ID" span={2}>
                <code>{task.id}</code>
              </Descriptions.Item>
              <Descriptions.Item label="样本名称">{task.sampleName}</Descriptions.Item>
              <Descriptions.Item label="状态">{getStatusTag(task.status)}</Descriptions.Item>
              <Descriptions.Item label="参考基因组">{task.referenceGenome || 'hg38'}</Descriptions.Item>
              <Descriptions.Item label="当前步骤">{task.currentStep}</Descriptions.Item>
              <Descriptions.Item label="创建时间" span={2}>
                {dayjs(task.createdAt).format('YYYY-MM-DD HH:mm:ss')}
              </Descriptions.Item>
              {task.completedAt && (
                <Descriptions.Item label="完成时间" span={2}>
                  {dayjs(task.completedAt).format('YYYY-MM-DD HH:mm:ss')}
                </Descriptions.Item>
              )}
            </Descriptions>
          </div>

          <Divider />

          <div>
            <Title level={4} style={{ marginBottom: 16 }}>
              分析进度
            </Title>
            <Progress
              percent={task.progressPercent}
              status={
                task.status === 'FAILED'
                  ? 'exception'
                  : task.status === 'COMPLETED'
                  ? 'success'
                  : 'active'
              }
              size="large"
              strokeColor={{
                '0%': '#108ee9',
                '100%': '#87d068',
              }}
            />
          </div>

          <Divider />

          {task.status === 'COMPLETED' && (
            <>
              <div>
                <Title level={4} style={{ marginBottom: 16 }}>
                  变异质量评估结果
                </Title>
                <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
                  <Col xs={12} sm={6}>
                    <Card>
                      <Statistic
                        title="总变异数"
                        value={task.qualityStats?.totalVariants || 0}
                        valueStyle={{ color: '#1890ff' }}
                        prefix={<FileTextOutlined />}
                      />
                    </Card>
                  </Col>
                  <Col xs={12} sm={6}>
                    <Card>
                      <Statistic
                        title="高质量变异"
                        value={task.qualityStats?.passedVariants || 0}
                        valueStyle={{ color: '#3f8600' }}
                        prefix={<SafetyOutlined />}
                      />
                    </Card>
                  </Col>
                  <Col xs={12} sm={6}>
                    <Card>
                      <Statistic
                        title={<span style={{ color: '#cf1322' }}>低质量变异 <WarningOutlined /></span>}
                        value={task.qualityStats?.lowQualityVariants || 0}
                        valueStyle={{ color: '#cf1322', fontWeight: 'bold' }}
                        prefix={<WarningOutlined />}
                      />
                    </Card>
                  </Col>
                  <Col xs={12} sm={6}>
                    <Card>
                      <Statistic
                        title="通过率"
                        value={task.qualityStats ? ((task.qualityStats.passedVariants / task.qualityStats.totalVariants) * 100).toFixed(1) : 0}
                        suffix="%"
                        valueStyle={{ color: '#52c41a' }}
                      />
                    </Card>
                  </Col>
                </Row>

                <Title level={5} style={{ marginBottom: 16, color: '#cf1322' }}>
                  <WarningOutlined /> 低质量变异详细统计（红色高亮）
                </Title>
                <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
                  <Col xs={12} sm={8}>
                    <Tooltip title="Variant Confidence/Quality by Depth < 2.0">
                      <Card style={{ borderLeft: '4px solid #cf1322' }}>
                        <Statistic
                          title="QD < 2.0"
                          value={task.qualityStats?.lowQDCount || 0}
                          valueStyle={{ color: '#cf1322' }}
                        />
                      </Card>
                    </Tooltip>
                  </Col>
                  <Col xs={12} sm={8}>
                    <Tooltip title="Phred-scaled p-value using Fisher's exact test to detect strand bias > 60.0">
                      <Card style={{ borderLeft: '4px solid #cf1322' }}>
                        <Statistic
                          title="FS > 60.0"
                          value={task.qualityStats?.highFSCount || 0}
                          valueStyle={{ color: '#cf1322' }}
                        />
                      </Card>
                    </Tooltip>
                  </Col>
                  <Col xs={12} sm={8}>
                    <Tooltip title="Variant Quality < 30.0">
                      <Card style={{ borderLeft: '4px solid #cf1322' }}>
                        <Statistic
                          title="QUAL < 30.0"
                          value={task.qualityStats?.lowQualCount || 0}
                          valueStyle={{ color: '#cf1322' }}
                        />
                      </Card>
                    </Tooltip>
                  </Col>
                </Row>

                <Title level={5} style={{ marginBottom: 16 }}>
                  按变异类型分类统计
                </Title>
                <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
                  <Col xs={12} sm={6}>
                    <Card>
                      <Statistic
                        title="高质量 SNPs"
                        value={task.qualityStats?.passedSNPs || 0}
                        valueStyle={{ color: '#52c41a' }}
                      />
                    </Card>
                  </Col>
                  <Col xs={12} sm={6}>
                    <Card>
                      <Statistic
                        title="高质量 Indels"
                        value={task.qualityStats?.passedIndels || 0}
                        valueStyle={{ color: '#52c41a' }}
                      />
                    </Card>
                  </Col>
                  <Col xs={12} sm={6}>
                    <Card style={{ borderLeft: '4px solid #cf1322' }}>
                      <Statistic
                        title={<Badge status="error" text="低质量 SNPs" />}
                        value={task.qualityStats?.lowQualitySNPs || 0}
                        valueStyle={{ color: '#cf1322' }}
                      />
                    </Card>
                  </Col>
                  <Col xs={12} sm={6}>
                    <Card style={{ borderLeft: '4px solid #cf1322' }}>
                      <Statistic
                        title={<Badge status="error" text="低质量 Indels" />}
                        value={task.qualityStats?.lowQualityIndels || 0}
                        valueStyle={{ color: '#cf1322' }}
                      />
                    </Card>
                  </Col>
                </Row>

                <Alert
                  message="质量过滤说明"
                  description={
                    <div>
                      <p><strong>QD (Quality by Depth):</strong> 变异置信度/深度，低于2.0通常表示低质量变异</p>
                      <p><strong>FS (Fisher Strand):</strong> 使用Fisher精确检验检测链偏好的Phred-scaled p值，高于60.0表示显著的链偏向</p>
                      <p><strong>QUAL:</strong> 变异质量值，低于30.0表示低质量的变异检测</p>
                      <p style={{ fontWeight: 'bold', color: '#cf1322' }}>注：低质量变异已在过滤后的VCF文件中标记为FILTER状态（红色高亮显示）</p>
                    </div>
                  }
                  type="info"
                  showIcon
                  style={{ marginBottom: 24 }}
                />
              </div>

              <Divider />

              <Result
                status="success"
                title="分析完成"
                subTitle="您的基因测序数据分析已完成，包括质量过滤。您可以下载原始或过滤后的VCF文件。"
                extra={[
                  <Space key="buttons" direction="vertical" style={{ width: '100%' }}>
                    <Button
                      type="primary"
                      size="large"
                      icon={<DownloadOutlined />}
                      onClick={handleDownload}
                    >
                      下载原始 VCF 文件
                    </Button>
                    <Button
                      size="large"
                      icon={<DownloadOutlined />}
                      onClick={() => alert('下载过滤后的VCF文件（含FILTER标记）')}
                      style={{ borderColor: '#3f8600', color: '#3f8600' }}
                    >
                      下载过滤后的 VCF 文件（推荐）
                    </Button>
                  </Space>,
                ]}
              />
            </>
          )}

          {task.status === 'FAILED' && (
            <Alert
              message="分析失败"
              description={task.errorMessage || '发生未知错误，请重新提交任务。'}
              type="error"
              showIcon
            />
          )}

          {['ALIGNING', 'VARIANT_CALLING', 'QUALITY_FILTERING', 'UPLOADING', 'QUEUED'].includes(task.status) && (
            <Result
              status="info"
              icon={<SyncOutlined spin />}
              title="分析进行中"
              subTitle={`当前步骤: ${task.currentStep}，请耐心等待...`}
            />
          )}

          <Divider />

          <div>
            <Title level={4} style={{ marginBottom: 16 }}>
              处理时间线
            </Title>
            <Timeline
              mode="left"
              items={getTimelineItems()}
            />
          </div>
        </Space>
      </Card>
    </div>
  );
};

export default TaskDetail;
