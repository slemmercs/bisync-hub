import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfigStepPrompt from './ConfigStepPrompt.vue'

describe('ConfigStepPrompt.vue', () => {
  it('disables Continue when configOption.required is true and input is empty', async () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'onedrive_remote',
        configState: 'choose_drive',
        configOption: {
          name: 'drive_id',
          help: 'Enter drive ID',
          required: true,
        },
      },
    })

    const btn = wrapper.findAll('button').find((b) => b.text().includes('Continue'))
    expect(btn).toBeTruthy()
    expect(btn!.attributes('disabled')).toBeDefined()

    await btn!.trigger('click')
    expect(wrapper.emitted('submit')).toBeFalsy()

    await wrapper.find('input').setValue('drv-123')
    expect(btn!.attributes('disabled')).toBeUndefined()

    await btn!.trigger('click')
    expect(wrapper.emitted('submit')).toEqual([['drv-123']])
  })

  it('allows empty submit when configOption.required is false', async () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'onedrive_remote',
        configState: 'drive_ok',
        configOption: {
          name: 'drive_ok',
          required: false,
        },
      },
    })

    const btn = wrapper.findAll('button').find((b) => b.text().includes('Continue'))
    expect(btn!.attributes('disabled')).toBeUndefined()
    await btn!.trigger('click')
    expect(wrapper.emitted('submit')).toEqual([['']])
  })

  it('renders option help, friendly title, step number, and radio cards for <= 8 choices', async () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'onedrive_remote',
        configState: 'choose_region',
        stepNumber: 2,
        configOption: {
          name: 'region',
          help: 'Choose national cloud region for OneDrive.\nDefault is global.',
          default: 'global',
          exclusive: true,
          examples: [
            { value: 'global', help: 'Microsoft Cloud Global' },
            { value: 'us', help: 'Microsoft Cloud for US Government' },
            { value: 'de', help: 'Microsoft Cloud Germany' },
            { value: 'cn', help: 'Azure and OneDrive operated by Vnet Group in China' },
          ],
        },
      },
    })

    expect(wrapper.text()).toContain('Step 2')
    expect(wrapper.text()).toContain('Choose Cloud Region')
    expect(wrapper.get('[data-testid="config-option-help"]').text()).toContain(
      'Choose national cloud region for OneDrive.'
    )
    expect(wrapper.findAll('input[type="radio"]')).toHaveLength(4)
    expect(wrapper.text()).toContain('Microsoft Cloud Global')
    expect(wrapper.text()).toContain('Default')
    // exclusive: true hides custom value toggle
    expect(wrapper.text()).not.toContain('Enter custom value')

    await wrapper.findAll('input[type="radio"]')[1].setValue(true)
    const btn = wrapper.findAll('button').find((b) => b.text().includes('Continue'))
    await btn!.trigger('click')
    expect(wrapper.emitted('submit')).toEqual([['us']])
  })

  it('allows switching to custom input when exclusive is false', async () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'onedrive_remote',
        configState: 'choose_type',
        configOption: {
          name: 'config_type',
          help: 'Type of connection',
          exclusive: false,
          examples: [
            { value: 'onedrive', help: 'OneDrive Personal or Business' },
            { value: 'sharepoint', help: 'Root Sharepoint site' },
          ],
        },
      },
    })

    const toggleBtn = wrapper.findAll('button').find((b) => b.text().includes('Enter custom value'))
    expect(toggleBtn).toBeTruthy()
    await toggleBtn!.trigger('click')

    await wrapper.find('input[type="text"]').setValue('url')
    const btn = wrapper.findAll('button').find((b) => b.text().includes('Continue'))
    await btn!.trigger('click')
    expect(wrapper.emitted('submit')).toEqual([['url']])
  })

  it('renders Yes/No buttons for bool options without examples', async () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'onedrive_remote',
        configState: 'drive_ok',
        configOption: {
          name: 'drive_ok',
          help: 'Is this the right drive?',
          type: 'bool',
          default: 'true',
        },
      },
    })

    const noBtn = wrapper.findAll('button').find((b) => b.text().includes('No (false)'))
    expect(noBtn).toBeTruthy()
    await noBtn!.trigger('click')

    const btn = wrapper.findAll('button').find((b) => b.text().includes('Continue'))
    await btn!.trigger('click')
    expect(wrapper.emitted('submit')).toEqual([['false']])
  })

  it('SEC-P1-01: does not expose password default in badge or placeholder', () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'secret_remote',
        configState: 'enter_secret',
        configOption: {
          name: 'pass',
          help: 'Enter secret password',
          is_password: true,
          default: 's3cr3t-default',
        },
      },
    })

    expect(wrapper.text()).not.toContain('s3cr3t-default')
    const input = wrapper.find('input[type="password"]')
    expect(input.exists()).toBe(true)
    expect(input.attributes('placeholder')).toBe('Enter secret value')
  })

  it('FE-P3-01: renders duplicate example values with unique keys', () => {
    const wrapper = mount(ConfigStepPrompt, {
      props: {
        remoteName: 'onedrive_remote',
        configState: 'choose_drive',
        configOption: {
          name: 'drive_id',
          help: 'Select drive',
          exclusive: true,
          examples: [
            { value: '', help: 'Option A' },
            { value: '', help: 'Option B' },
          ],
        },
      },
    })

    expect(wrapper.findAll('input[type="radio"]')).toHaveLength(2)
    expect(wrapper.text()).toContain('Option A')
    expect(wrapper.text()).toContain('Option B')
  })
})
