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
})
