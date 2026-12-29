import { models } from '../../../wailsjs/go/models'
import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useImageStore } from '../image'

describe('useImageStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  // ---------------------------------------------------------------------------
  // addImage
  // ---------------------------------------------------------------------------
  describe('addImage', () => {
    it('adds an image with name and tag', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      expect(store.images).toHaveLength(1)
      expect(store.images[0].fullName).toBe('nginx:latest')
      expect(store.images[0].selected).toBe(true)
    })

    it('prevents duplicate images', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('nginx', 'latest')
      expect(store.images).toHaveLength(1)
    })

    it('allows same name with different tags', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('nginx', 'alpine')
      expect(store.images).toHaveLength(2)
    })
  })

  // ---------------------------------------------------------------------------
  // Parser semantics are tested by Go. The store consumes its canonical output.
  describe('batchImport', () => {
    it('preserves order, canonical tags and registry ports', () => {
      const store = useImageStore()
      store.batchImport(new models.Manifest({
        images:[{name:'nginx',tag:'latest'}, {name:'redis',tag:'7.2'}, {name:'localhost:5000/db',tag:'16'}],
      }))
      expect(store.selectedImages.map(i => i.fullName)).toEqual(['nginx:latest','redis:7.2','localhost:5000/db:16'])
    })

    it('deduplicates within the batch and against existing images', () => {
      const store = useImageStore()
      store.addImage('nginx','latest')
      const row = {name:'redis',tag:'7.2'}
      expect(store.batchImport(new models.Manifest({
        images:[{name:'nginx',tag:'latest'}, row, row],
      }))).toBe(1)
      expect(store.images).toHaveLength(2)
    })

    it('leaves the queue unchanged for blank or comment-only input', () => {
      const store = useImageStore()
      expect(store.batchImport(new models.Manifest({images:[]}))).toBe(0)
      expect(store.images).toHaveLength(0)
    })
  })

  // ---------------------------------------------------------------------------
  // removeImage
  // ---------------------------------------------------------------------------
  describe('removeImage', () => {
    it('removes image at index', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.removeImage(0)
      expect(store.images).toHaveLength(1)
      expect(store.images[0].fullName).toBe('redis:7.2')
    })
  })

  // ---------------------------------------------------------------------------
  // clearAll
  // ---------------------------------------------------------------------------
  describe('clearAll', () => {
    it('removes all images', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.clearAll()
      expect(store.images).toHaveLength(0)
    })
  })

  // ---------------------------------------------------------------------------
  // toggleSelect / selectAll / deselectAll / selectedImages
  // ---------------------------------------------------------------------------
  describe('selection', () => {
    it('toggleSelect flips selection', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      expect(store.images[0].selected).toBe(true)
      store.toggleSelect(0)
      expect(store.images[0].selected).toBe(false)
      store.toggleSelect(0)
      expect(store.images[0].selected).toBe(true)
    })

    it('selectAll marks all selected', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.toggleSelect(0)
      expect(store.images[0].selected).toBe(false)
      store.selectAll()
      expect(store.selectedImages).toHaveLength(2)
    })

    it('deselectAll marks all unselected', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.deselectAll()
      expect(store.selectedImages).toHaveLength(0)
    })
  })

  // ---------------------------------------------------------------------------
  // setRemoteExists
  // ---------------------------------------------------------------------------
  describe('setRemoteExists', () => {
    it('sets remoteExists flag on matching image', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.setRemoteExists('nginx:latest', true)
      expect(store.images[0].remoteExists).toBe(true)
    })

    it('does nothing for non-matching image', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.setRemoteExists('redis:7.2', true)
      expect(store.images[0].remoteExists).toBeUndefined()
    })
  })
})

it('merges Docker results without discarding manual selections or tags', () => {
  setActivePinia(createPinia())
  const store = useImageStore()
  store.addImage('app','1')
  store.addImage('app','2')
  store.mergeLocal([{name:'app',tag:'2',size:123},{name:'other',tag:'3',size:42}])
  expect(store.selectedImages.map(i=>i.fullName)).toEqual(['app:1','app:2'])
  expect(store.images.map(i=>i.localExists)).toEqual([false,true,true])
})
